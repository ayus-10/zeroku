package server

import (
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"net/http"
	"os"
	"path/filepath"
	"time"

	"github.com/ayus-10/zeroku/internal/api"
	"github.com/ayus-10/zeroku/internal/app"
	"github.com/ayus-10/zeroku/internal/deployer"
	"github.com/ayus-10/zeroku/internal/state"
)

type flushWriter struct {
	w  http.ResponseWriter
	rc *http.ResponseController
}

func parseDeployRequest(r *http.Request) (api.DeployRequest, error) {
	var req api.DeployRequest

	if err := json.NewDecoder(r.Body).Decode(&req); err != nil {
		return req, errors.New("invalid JSON body")
	}

	if req, err := validateDeployRequestPayload(req); err != nil {
		return req, err
	}

	return req, nil
}

func newFlushWriter(w http.ResponseWriter) *flushWriter {
	w.Header().Set("Content-Type", "text/plain; charset=utf-8")
	w.Header().Set("Cache-Control", "no-cache")
	w.Header().Set("X-Accel-Buffering", "no")
	return &flushWriter{
		w:  w,
		rc: http.NewResponseController(w),
	}
}

func (f *flushWriter) Write(p []byte) (int, error) {
	n, err := f.w.Write(p)
	_ = f.rc.Flush()
	return n, err
}

func (f *flushWriter) Printf(format string, args ...any) {
	fmt.Fprintf(f, format, args...)
}

func (s *Server) DeployHandler(w http.ResponseWriter, r *http.Request) {
	req, err := parseDeployRequest(r)
	if err != nil {
		http.Error(w, err.Error(), http.StatusBadRequest)
		return
	}

	appName := r.PathValue("name")
	if err := app.ValidateRouteName(appName); err != nil {
		http.Error(w, err.Error(), http.StatusBadRequest)
		return
	}

	fw := newFlushWriter(w)
	ctx := r.Context()

	fw.Printf("===> cloning %s\n", req.Repo)

	tempDir, err := os.MkdirTemp("", "zeroku-")
	defer os.RemoveAll(tempDir)
	if err != nil {
		fw.Printf("ERROR: create temp dir: %v\n", err)
		return
	}

	commitID, err := deployer.Clone(ctx, fw, req.Repo, req.GitRef, tempDir)
	if err != nil {
		fw.Printf("ERROR: clone: %v\n", err)
		return
	}

	fw.Printf("===> building (commit %s)\n", commitID)

	if err := s.store.UpsertApp(appName, req.Repo, req.ContainerPort, req.Env); err != nil {
		fw.Printf("ERROR: save app: %v\n", err)
		return
	}

	rel, err := s.store.BeginRelease(appName, commitID)
	if err != nil {
		fw.Printf("ERROR: begin release: %v\n", err)
		return
	}

	var started bool
	fail := func(msg string, err error) {
		fw.Printf("ERROR: %s: %v\n", msg, err)
		cctx := context.WithoutCancel(ctx) // cleanup must survive a cancelled request
		if started {
			_ = deployer.StopContainer(cctx, fw, rel.Container)
		}
		_ = s.store.UpdateRelease(appName, rel.ID, func(r *state.Release) {
			r.Status = state.StatusFailed
			r.Error = err.Error()
		})
	}

	if err := deployer.Build(ctx, fw, tempDir, rel.Image); err != nil {
		fail("build", err)
		return
	}

	fw.Printf("===> build complete: %s\n", rel.Image)

	hostPort, err := deployer.AllocPort(s.store.UsedPorts())
	if err != nil {
		fail("allocate port", err)
		return
	}

	envFile := fmt.Sprintf("%s/env/%s", s.cfg.StateDir, rel.Container)
	if err := os.MkdirAll(filepath.Dir(envFile), 0o755); err != nil {
		fail("create env dir", err)
		return
	}

	if err := deployer.WriteEnvFile(envFile, req.ContainerPort, req.Env); err != nil {
		fail("write env file", err)
		return
	}

	fw.Printf("===> deploying %s on port %d\n", rel.Container, hostPort)

	started = true
	if err := deployer.RunContainer(ctx, fw, rel.Container, rel.Image, envFile, hostPort, req.ContainerPort); err != nil {
		fail("run container", err)
		return
	}

	if err := s.store.UpdateRelease(appName, rel.ID, func(r *state.Release) {
		r.HostPort = hostPort
		r.EnvFile = envFile
		r.Status = state.StatusRunning
	}); err != nil {
		fail("update release", err)
		return
	}

	fw.Printf("===> waiting for health check\n")

	if err := deployer.WaitHealthy(ctx, hostPort, s.cfg.ServiceURL("/"), 30*time.Second); err != nil {
		deployer.StreamLogs(ctx, fw, rel.Container, 30)
		fail("health check", err)
		return
	}

	cctx, cancel := context.WithTimeout(context.WithoutCancel(ctx), time.Minute)
	defer cancel()

	prev, err := s.store.SetCurrent(appName, rel.ID)
	if err != nil {
		fail("set current", err)
		return
	}

	fw.Printf("===> updating proxy\n")
	if err := s.syncProxy(cctx); err != nil {
		if prev != nil {
			_, _ = s.store.SetCurrent(appName, prev.ID)
		} else {
			_ = s.store.ClearCurrent(appName)
		}
		fail("sync proxy", err)
		return
	}

	if prev != nil {
		fw.Printf("===> stopping previous release %d\n", prev.ID)
		if err := deployer.StopContainer(cctx, fw, prev.Container); err != nil {
			fw.Printf("WARN: stop previous container: %v\n", err)
		} else if err := s.store.StopRelease(appName, prev.ID); err != nil {
			fw.Printf("WARN: record stopped release: %v\n", err)
		}
	}

	fw.Printf("URL: %s\n", s.appURL(appName))
}
