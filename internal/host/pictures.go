package host

import (
	"bytes"
	"fmt"
	"io"
	"os"
	"sync"
	"sync/atomic"
	"time"

	tea "charm.land/bubbletea/v2"
	uv "github.com/charmbracelet/ultraviolet"

	"github.com/mad01/box/internal/picture"
	"github.com/mad01/box/internal/pixel"
)

// pictureView is a view that can have pictures over its text.
type pictureView interface {
	WantsPictures() bool
	TextSize() pixel.TextSize
	SetPen(pen *picture.Pen)
	Pictures() []picture.Picture
}

// catchUp is how long after a message the pictures are looked at again, for a
// change the text does not show and the program so writes nothing for.
const catchUp = 40 * time.Millisecond

// What is between these two shows at once.
const (
	SyncStart = "\x1b[?2026h"
	SyncEnd   = "\x1b[?2026l"
)

// What a program writes that takes the images off the screen.
var (
	enterAltScreen = []byte("\x1b[?1049h")
	leaveAltScreen = []byte("\x1b[?1049l")
	eraseScreen    = []byte("\x1b[2J")
)

// PictureWriter is what a program writes its screen to. After each write it
// puts the pictures of the view back in their places, since the program knows
// nothing of them and scrolls them away with the text.
type PictureWriter struct {
	out  io.Writer
	view *SharedView
	// cell is the size of a cell, which may change while the program runs.
	cell atomic.Pointer[pixel.Cell]

	mu      sync.Mutex // held while writing, so nothing gets in between
	allowed bool       // the terminal said it shows images
	left    bool       // the last switch of screens went away from the images
	again   bool       // ask the terminal again once the program has it back
	scheme  pixel.Scheme
	drawn   drawnFor // what board is for
	board   *picture.Board
}

// drawnFor is what the images on a terminal depend on besides the view.
type drawnFor struct {
	cell   pixel.Cell
	scheme pixel.Scheme
}

// NewPictureWriter returns a writer to out for the program that runs its Model,
// on a terminal with cells of the size given.
func NewPictureWriter(out io.Writer, view *SharedView, cell pixel.Cell) *PictureWriter {
	w := &PictureWriter{out: out, view: view}
	w.cell.Store(&cell)
	return w
}

// Model returns the model to run on w: the view, with its pictures.
func (w *PictureWriter) Model() tea.Model { return pictured{SharedView: w.view, writer: w} }

// SetCell sets the size of a cell, for a terminal that was resized.
func (w *PictureWriter) SetCell(cell pixel.Cell) { w.cell.Store(&cell) }

func (w *PictureWriter) Write(p []byte) (int, error) {
	w.mu.Lock()
	defer w.mu.Unlock()
	written := len(p)
	if bytes.Contains(p, leaveAltScreen) {
		w.left = true
		p = append(bytes.Clone(p), pixel.UnwatchScheme...)
	} else if bytes.Contains(p, enterAltScreen) {
		w.left = false
	}
	if w.board != nil {
		if bytes.Contains(p, leaveAltScreen) {
			// The images go before the screen they are on.
			if _, err := io.WriteString(w.out, w.board.Clear()); err != nil {
				return 0, err
			}
			w.allowed, w.again, w.board = false, true, nil
		} else if bytes.Contains(p, eraseScreen) || bytes.Contains(p, enterAltScreen) {
			p = append(bytes.Clone(p), w.board.Clear()...)
		}
	}
	if _, err := w.out.Write(p); err != nil {
		return 0, err
	}
	return written, w.show("")
}

// show puts the pictures of the view on the terminal, after what cleared takes
// off it. Both go out as one update: the images take a while to draw, and the
// screen would be empty for that long. The caller holds mu.
func (w *PictureWriter) show(cleared string) error {
	if !w.allowed || w.left {
		return nil
	}
	if now := (drawnFor{*w.cell.Load(), w.scheme}); w.board == nil || now != w.drawn {
		if w.board != nil {
			cleared += w.board.Clear()
			w.board = nil
		}
		w.drawn = now
		pen, err := picture.NewPen(now.cell, w.view.textSize(), now.scheme)
		if err != nil {
			w.allowed = false // no cell size, so it stays text
			w.view.setPen(nil)
			_, err := io.WriteString(w.out, cleared)
			return err
		}
		w.view.setPen(pen)
		w.board = picture.NewBoard(now.cell)
	}
	images, err := w.board.Show(w.view.pictures())
	if err != nil {
		return err
	}
	images = cleared + images
	if images == "" {
		return nil
	}
	// The program counts on the cursor being where it left it.
	_, err = io.WriteString(w.out, SyncStart+"\x1b7"+images+"\x1b8"+SyncEnd)
	return err
}

func (w *PictureWriter) refresh() {
	w.mu.Lock()
	defer w.mu.Unlock()
	_ = w.show("") // the program's own next write fails too, and says so
}

// allow starts the pictures.
func (w *PictureWriter) allow() {
	w.mu.Lock()
	w.allowed = true
	w.mu.Unlock()
	w.refresh()
}

// askAgain reports, once, that the program left the screen with images on it. A
// program that still gets messages then only lent the terminal to another one,
// whose output comes through Write too, so pictures wait for a new answer.
func (w *PictureWriter) askAgain() bool {
	w.mu.Lock()
	defer w.mu.Unlock()
	again := w.again
	w.again = false
	return again
}

// setScheme draws the pictures for a terminal that is dark or light.
func (w *PictureWriter) setScheme(s pixel.Scheme) {
	w.mu.Lock()
	w.scheme = s
	w.mu.Unlock()
	w.refresh()
}

// repaint sends every image again, for a terminal that lost them.
func (w *PictureWriter) repaint() {
	w.mu.Lock()
	defer w.mu.Unlock()
	if w.board != nil {
		_ = w.show(w.board.Clear()) // see refresh
	}
}

// ttyPictures is a PictureWriter on a tty, which the program also asks things
// it cannot ask a plain writer, such as its size.
type ttyPictures struct {
	*os.File
	writer *PictureWriter
}

func (t ttyPictures) Write(p []byte) (int, error)       { return t.writer.Write(p) }
func (t ttyPictures) WriteString(s string) (int, error) { return t.writer.Write([]byte(s)) }

// runPictures is Run for a model that has pictures.
func runPictures(
	model tea.Model,
	feed func(send func(tea.Msg)) (stop func()),
	opts ...tea.ProgramOption,
) error {
	tty, err := os.OpenFile(TTYPath, os.O_RDWR, 0)
	if err != nil {
		return fmt.Errorf("open terminal: %w", err)
	}
	defer tty.Close()
	_, _, cell, err := TTYSize(int(tty.Fd()))
	if err != nil {
		return err
	}
	view := NewSharedView(model)
	w := NewPictureWriter(tty, view, cell)
	resized := func(m tea.Model, msg tea.Msg) tea.Msg {
		if _, ok := msg.(tea.WindowSizeMsg); ok {
			if _, _, cell, err := TTYSize(int(tty.Fd())); err == nil {
				w.SetCell(cell)
			}
		}
		return msg
	}
	return RunOn(w.Model(), feed, append(opts, tea.WithInput(tty),
		tea.WithOutput(ttyPictures{File: tty, writer: w}), tea.WithFilter(resized))...)
}

// pictured is a view on one terminal with pictures over it.
type pictured struct {
	*SharedView
	writer *PictureWriter
}

type catchUpMsg struct{}

// ask asks the terminal whether it is dark or light, and shows images.
var ask = tea.Raw(pixel.WatchScheme + pixel.Query)

func (m pictured) Init() tea.Cmd { return tea.Batch(m.SharedView.Init(), ask) }

func (m pictured) Update(msg tea.Msg) (tea.Model, tea.Cmd) {
	if m.writer.askAgain() {
		next, cmd := m.Update(msg)
		return next, tea.Batch(ask, cmd)
	}
	switch msg := msg.(type) {
	case uv.KittyGraphicsEvent:
		if string(msg.Payload) == "OK" {
			m.writer.allow()
			return m, tea.ClearScreen // the layout is another one now
		}
		return m, nil
	case catchUpMsg:
		m.writer.refresh()
		return m, nil
	case uv.DarkColorSchemeEvent:
		m.writer.setScheme(pixel.Dark)
	case uv.LightColorSchemeEvent:
		m.writer.setScheme(pixel.Light)
	case tea.FocusMsg:
		m.writer.repaint()
	}
	// The view may have a use of its own for the colors and the focus.
	_, cmd := m.SharedView.Update(msg)
	return m, tea.Batch(cmd, tea.Tick(catchUp, func(time.Time) tea.Msg { return catchUpMsg{} }))
}

func (m pictured) View() tea.View {
	v := m.SharedView.View()
	v.ReportFocus = true
	return v
}

// WantsPictures reports whether the view is to have pictures over its text.
func (v *SharedView) WantsPictures() bool {
	view, ok := v.view.(pictureView)
	return ok && view.WantsPictures()
}

func (v *SharedView) textSize() pixel.TextSize {
	if view, ok := v.view.(pictureView); ok {
		return view.TextSize()
	}
	return 0
}

func (v *SharedView) setPen(pen *picture.Pen) {
	v.mu.Lock()
	defer v.mu.Unlock()
	if view, ok := v.view.(pictureView); ok {
		view.SetPen(pen)
	}
}

func (v *SharedView) pictures() []picture.Picture {
	v.mu.Lock()
	defer v.mu.Unlock()
	if view, ok := v.view.(pictureView); ok {
		return view.Pictures()
	}
	return nil
}
