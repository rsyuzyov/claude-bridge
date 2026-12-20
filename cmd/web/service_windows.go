//go:build windows

package main

// Родная Windows-служба: SCM вызывает Execute, стоп/шатдаун гасит http.Server.

import (
	"context"
	"fmt"
	"net/http"
	"os"
	"time"

	"golang.org/x/sys/windows/svc"
)

const serviceName = "ClaudeBridgeWeb"

type bridgeService struct{}

func (service *bridgeService) Execute(args []string, changeRequests <-chan svc.ChangeRequest, statusChanges chan<- svc.Status) (ssec bool, errno uint32) {
	statusChanges <- svc.Status{State: svc.StartPending}
	listener, listenErr := listenBridge(listenAddress())
	if listenErr != nil {
		fmt.Fprintln(os.Stderr, "service listen:", listenErr)
		return
	}
	server := &http.Server{Handler: buildMux(), ReadHeaderTimeout: 10 * time.Second}
	serverDone := make(chan struct{})
	go func() {
		defer close(serverDone)
		if serveErr := server.Serve(listener); serveErr != nil && serveErr != http.ErrServerClosed {
			fmt.Fprintln(os.Stderr, "service http:", serveErr)
		}
	}()
	statusChanges <- svc.Status{State: svc.Running, Accepts: svc.AcceptStop | svc.AcceptShutdown}
	for {
		select {
		case changeRequest := <-changeRequests:
			switch changeRequest.Cmd {
			case svc.Stop, svc.Shutdown:
				statusChanges <- svc.Status{State: svc.StopPending}
				shutdownCtx, cancel := context.WithTimeout(context.Background(), 5*time.Second)
				server.Shutdown(shutdownCtx)
				cancel()
				<-serverDone
				return
			case svc.Interrogate:
				statusChanges <- changeRequest.CurrentStatus
			}
		case <-serverDone:
			return
		}
	}
}

// runAsWindowsService возвращает true, если процесс запущен SCM: тогда
// управление уходит в svc.Run и обычный main завершаться не должен.
func runAsWindowsService() bool {
	isService, err := svc.IsWindowsService()
	if err != nil || !isService {
		return false
	}
	if err := svc.Run(serviceName, &bridgeService{}); err != nil {
		fmt.Fprintln(os.Stderr, "service run:", err)
	}
	return true
}
