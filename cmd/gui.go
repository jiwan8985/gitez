package cmd

import (
	"fmt"
	"gez/internal/webui"
	"net"
	"os"
	"os/exec"
	"runtime"
	"strconv"
	"time"

	"github.com/spf13/cobra"
)

var guiCmd = &cobra.Command{
	Use:     "gui",
	Short:   "브라우저 기반 Git GUI 실행",
	Long:    `웹 브라우저에서 Git GUI를 실행합니다. GitKraken/SourceTree처럼 클릭으로 git 작업을 수행할 수 있습니다.`,
	Aliases: []string{"web"},
	Run: func(cmd *cobra.Command, args []string) {
		dir, _ := os.Getwd()
		runGUIFull(dir, guiOptionsFromFlags(cmd))
	},
}

// guiOptions are the Web GUI launch settings shared by `gez` and `gez gui`.
type guiOptions struct {
	Host    string
	Port    int
	Browser bool
}

func guiOptionsFromFlags(cmd *cobra.Command) guiOptions {
	host, _ := cmd.Flags().GetString("host")
	port, _ := cmd.Flags().GetInt("port")
	noBrowser, _ := cmd.Flags().GetBool("no-browser")
	return guiOptions{Host: host, Port: port, Browser: !noBrowser}
}

// addGUIFlags registers the Web GUI flags on cmd.
func addGUIFlags(cmd *cobra.Command) {
	cmd.Flags().IntP("port", "P", 7777, "HTTP 포트")
	cmd.Flags().String("host", webui.DefaultHost, "바인딩 주소 (기본: 이 PC에서만 접속 가능. 0.0.0.0 = 외부 접속 허용)")
	cmd.Flags().Bool("no-browser", false, "브라우저를 자동으로 열지 않음")
}

func runGUIFull(dir string, opt guiOptions) {
	srv := webui.NewServer(dir, opt.Host, opt.Port)

	// Browsers reach a wildcard bind through loopback; a specific address as given.
	browseHost := srv.Host
	if browseHost == "0.0.0.0" || browseHost == "::" {
		browseHost = webui.DefaultHost
	}
	addr := "http://" + net.JoinHostPort(browseHost, strconv.Itoa(srv.Port))
	fmt.Printf("\n  gez GUI  →  %s\n\n", addr)
	if !srv.IsLoopback() {
		fmt.Printf("  ⚠  %s 에 바인딩됨 — 같은 네트워크의 다른 기기에서도 접속할 수 있습니다.\n\n", srv.Addr())
	}
	fmt.Printf("  종료: Ctrl+C\n\n")

	if opt.Browser {
		go func() {
			time.Sleep(300 * time.Millisecond)
			openBrowser(addr)
		}()
	}

	if err := srv.ListenAndServe(); err != nil {
		fmt.Printf("서버 오류: %v\n", err)
		os.Exit(1)
	}
}

func openBrowser(url string) {
	var cmd *exec.Cmd
	switch runtime.GOOS {
	case "darwin":
		cmd = exec.Command("open", url)
	case "windows":
		cmd = exec.Command("cmd", "/c", "start", url)
	default:
		// Linux: try xdg-open, then fallback
		cmd = exec.Command("xdg-open", url)
	}
	_ = cmd.Start()
}

func init() {
	addGUIFlags(guiCmd)
	rootCmd.AddCommand(guiCmd)
}
