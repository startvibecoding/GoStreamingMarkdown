// GoStreamingMarkdown is a zero-dependency CLI tool that renders Markdown to styled
// ANSI terminal output. It supports both one-shot and streaming modes.
//
// Usage:
//
//	GoStreamingMarkdown [flags] [file]
//	cat README.md | GoStreamingMarkdown
//	GoStreamingMarkdown --stream --delay 50ms input.md
//
// If no file is given, reads from stdin.
package main

import (
	"bufio"
	"fmt"
	"io"
	"os"
	"os/signal"
	"strconv"
	"strings"
	"time"

	"github.com/startvibecoding/GoStreamingMarkdown/parser"
	"github.com/startvibecoding/GoStreamingMarkdown/renderer"
)

func main() {
	args := os.Args[1:]

	// Parse flags
	filePath := ""
	haveFile := false
	streamMode := false
	delay := 0
	themeName := "auto"
	width := 0

	for i := 0; i < len(args); i++ {
		arg := args[i]
		switch arg {
		case "-h", "--help":
			printUsage()
			os.Exit(0)
		case "-s", "--stream":
			streamMode = true
		case "-d", "--delay":
			value, ok := flagValue(args, &i)
			if !ok {
				fatal("missing value for %s", arg)
			}
			d, err := time.ParseDuration(value)
			if err != nil {
				fatal("invalid duration: %s", value)
			}
			delay = int(d)
		case "-t", "--theme":
			value, ok := flagValue(args, &i)
			if !ok {
				fatal("missing value for %s", arg)
			}
			themeName = value
		case "-w", "--width":
			value, ok := flagValue(args, &i)
			if !ok {
				fatal("missing value for %s", arg)
			}
			w, err := strconv.Atoi(value)
			if err != nil || w <= 0 {
				fatal("invalid width: %s", value)
			}
			width = w
		case "--":
			for _, rest := range args[i+1:] {
				if haveFile {
					fatal("unexpected argument: %s", rest)
				}
				filePath, haveFile = rest, true
			}
			i = len(args)
		default:
			if strings.HasPrefix(arg, "-") && arg != "-" {
				fatal("unknown flag: %s", arg)
			}
			if haveFile {
				fatal("unexpected argument: %s", arg)
			}
			filePath, haveFile = arg, true
		}
	}

	// Detect terminal width
	if width == 0 {
		width = detectWidth()
	}

	// Select theme
	var theme *renderer.Theme
	switch themeName {
	case "dark":
		theme = renderer.DefaultTheme()
	case "light":
		theme = renderer.LightTheme()
	case "auto":
		theme = autoDetectTheme()
	default:
		fatal("unknown theme %q (want auto, dark, or light)", themeName)
	}

	// Open input ("-" means stdin).
	var input io.Reader
	if filePath != "" && filePath != "-" {
		f, err := os.Open(filePath)
		if err != nil {
			fatal("cannot open %s: %v", filePath, err)
		}
		defer f.Close()
		input = f
	} else {
		input = os.Stdin
	}

	if streamMode {
		if err := runStream(input, width, theme, time.Duration(delay)); err != nil {
			fatal("%v", err)
		}
		return
	}
	runOneShot(input, width, theme)
}

// flagValue consumes the next argument as a flag value.
func flagValue(args []string, i *int) (string, bool) {
	if *i+1 >= len(args) {
		return "", false
	}
	*i = *i + 1
	return args[*i], true
}

func runOneShot(input io.Reader, width int, theme *renderer.Theme) {
	src, err := io.ReadAll(input)
	if err != nil {
		fatal("read error: %v", err)
	}
	doc := parser.Parse(string(src), parser.DefaultOption())
	r := renderer.New(theme, width)
	fmt.Print(r.Render(doc))
}

func runStream(input io.Reader, width int, theme *renderer.Theme, delay time.Duration) error {
	scanner := bufio.NewScanner(input)
	scanner.Buffer(make([]byte, 0, 64*1024), 4*1024*1024)

	var accumulated strings.Builder

	// Restore the terminal on Ctrl-C as well as on normal exit.
	interrupt := make(chan os.Signal, 1)
	signal.Notify(interrupt, os.Interrupt)
	defer signal.Stop(interrupt)
	done := make(chan struct{})
	defer close(done)

	fmt.Print("\033[?1049h")       // enter alternate screen
	defer fmt.Print("\033[?1049l") // leave alternate screen

	go func() {
		select {
		case <-interrupt:
			fmt.Print("\033[?1049l")
			os.Exit(130)
		case <-done:
		}
	}()

	for scanner.Scan() {
		line := scanner.Text()
		if accumulated.Len() > 0 {
			accumulated.WriteByte('\n')
		}
		accumulated.WriteString(line)

		// Parse with speculative rewrite (mirrors Swift StreamedMarkdownController)
		doc := parser.Parse(accumulated.String(), parser.StreamOption())
		r := renderer.New(theme, width)
		output := r.Render(doc)

		fmt.Print("\033[H\033[2J") // move cursor to top-left, clear screen
		fmt.Print(output)

		if delay > 0 {
			time.Sleep(delay)
		}
	}
	return scanner.Err()
}

// autoDetectTheme checks COLORFGBG to detect light/dark terminal.
func autoDetectTheme() *renderer.Theme {
	fgbg := os.Getenv("COLORFGBG")
	if fgbg != "" {
		parts := strings.Split(fgbg, ";")
		if len(parts) >= 2 {
			bg := parts[len(parts)-1]
			switch bg {
			case "0", "1", "2", "3", "4", "5", "6", "7":
				return renderer.DefaultTheme() // dark background
			default:
				return renderer.LightTheme() // light background
			}
		}
	}
	// Check TERM_PROGRAM for known dark-default terminals
	term := os.Getenv("TERM_PROGRAM")
	switch term {
	case "iTerm.app", "Apple_Terminal", "WezTerm", "Alacritty", "kitty", "ghostty":
		return renderer.DefaultTheme()
	}
	return renderer.DefaultTheme()
}

func detectWidth() int {
	if cols := os.Getenv("COLUMNS"); cols != "" {
		if w, err := strconv.Atoi(cols); err == nil && w > 0 {
			return w
		}
	}
	// Fallback; ioctl TIOCGWINSZ would require platform-specific code.
	return 80
}

func printUsage() {
	fmt.Print(`GoStreamingMarkdown — zero-dependency Markdown → ANSI terminal renderer

USAGE
  GoStreamingMarkdown [flags] [file]
  cat README.md | GoStreamingMarkdown

FLAGS
  -h, --help          Show this help
  -s, --stream        Streaming mode (renders growing document in-place)
  -d, --delay <dur>   Delay between stream updates (e.g. 50ms, 1s)
  -t, --theme <name>  Theme: auto (default), dark, or light
  -w, --width <cols>  Terminal width (default: 80)

EXAMPLES
  GoStreamingMarkdown README.md
  GoStreamingMarkdown -w 100 -t light doc.md
  cat stream.txt | GoStreamingMarkdown --stream --delay 100ms
  echo '# Hello **world**' | GoStreamingMarkdown
`)
}

func fatal(format string, args ...interface{}) {
	fmt.Fprintf(os.Stderr, "GoStreamingMarkdown: "+format+"\n", args...)
	os.Exit(1)
}
