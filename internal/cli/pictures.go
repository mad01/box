package cli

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
	"github.com/mad01/box/internal/rexplugin"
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

// What a program writes that takes the images off the screen.
var (
	enterAltScreen = []byte("\x1b[?1049h")
	leaveAltScreen = []byte("\x1b[?1049l")
	eraseScreen    = []byte("\x1b[2J")
)

// pictureWriter is what a program writes its screen to. After each write it
// puts the pictures of the view back in their places, since the program knows
// nothing of them and scrolls them away with the text.
type pictureWriter struct {
	out  io.Writer
	view *sharedView
	// cell is the size of a cell, which may change while the program runs.
	cell atomic.Pointer[pixel.Cell]

	mu      sync.Mutex // held while writing, so nothing gets in between
	allowed bool       // the terminal said it shows images
	scheme  pixel.Scheme
	drawn   drawnFor // what board is for
	board   *picture.Board
}

// drawnFor is what the images on a terminal depend on besides the view.
type drawnFor struct {
	cell   pixel.Cell
	scheme pixel.Scheme
}

func newPictureWriter(out io.Writer, view *sharedView, cell pixel.Cell) *pictureWriter {
	w := &pictureWriter{out: out, view: view}
	w.cell.Store(&cell)
	return w
}

func (w *pictureWriter) Write(p []byte) (int, error) {
	w.mu.Lock()
	defer w.mu.Unlock()
	written := len(p)
	if bytes.Contains(p, leaveAltScreen) {
		p = append(bytes.Clone(p), pixel.UnwatchScheme...)
	}
	if w.board != nil {
		if bytes.Contains(p, leaveAltScreen) {
			// The images go before the screen they are on.
			if _, err := io.WriteString(w.out, w.board.Clear()); err != nil {
				return 0, err
			}
			w.allowed, w.board = false, nil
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
func (w *pictureWriter) show(cleared string) error {
	if !w.allowed {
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
		w.board = picture.NewBoard(pen)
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
	_, err = io.WriteString(w.out, syncStart+"\x1b7"+images+"\x1b8"+syncEnd)
	return err
}

func (w *pictureWriter) refresh() {
	w.mu.Lock()
	defer w.mu.Unlock()
	_ = w.show("") // the program's own next write fails too, and says so
}

// allow starts the pictures.
func (w *pictureWriter) allow() {
	w.mu.Lock()
	w.allowed = true
	w.mu.Unlock()
	w.refresh()
}

// setScheme draws the pictures for a terminal that is dark or light.
func (w *pictureWriter) setScheme(s pixel.Scheme) {
	w.mu.Lock()
	w.scheme = s
	w.mu.Unlock()
	w.refresh()
}

// repaint sends every image again, for a terminal that lost them.
func (w *pictureWriter) repaint() {
	w.mu.Lock()
	defer w.mu.Unlock()
	if w.board != nil {
		_ = w.show(w.board.Clear()) // see refresh
	}
}

// cellOf returns the size of a cell on a terminal, zero when it does not say.
func cellOf(size rexplugin.Size) pixel.Cell {
	return pixel.Cell{W: float64(size.CellWidth), H: float64(size.CellHeight)}
}

// ttyPictures is a pictureWriter on a tty, which the program also asks things
// it cannot ask a plain writer, such as its size.
type ttyPictures struct {
	*os.File
	writer *pictureWriter
}

func (t ttyPictures) Write(p []byte) (int, error)       { return t.writer.Write(p) }
func (t ttyPictures) WriteString(s string) (int, error) { return t.writer.Write([]byte(s)) }

// runPictures runs a program as runTUI does, with the pictures of model.
func runPictures(model tea.Model, feed func(send func(tea.Msg)) (stop func())) error {
	tty, err := os.OpenFile(ttyPath, os.O_RDWR, 0)
	if err != nil {
		return fmt.Errorf("open terminal: %w", err)
	}
	defer tty.Close()
	size, err := ttySize(int(tty.Fd()))
	if err != nil {
		return err
	}
	view := newSharedView(model)
	w := newPictureWriter(tty, view, cellOf(size))
	resized := func(m tea.Model, msg tea.Msg) tea.Msg {
		if _, ok := msg.(tea.WindowSizeMsg); ok {
			if size, err := ttySize(int(tty.Fd())); err == nil {
				cell := cellOf(size)
				w.cell.Store(&cell)
			}
		}
		return msg
	}
	return runOn(pictured{sharedView: view, writer: w}, feed, tea.WithInput(tty),
		tea.WithOutput(ttyPictures{File: tty, writer: w}), tea.WithFilter(resized))
}

// pictured is a view on one terminal with pictures over it.
type pictured struct {
	*sharedView
	writer *pictureWriter
}

type catchUpMsg struct{}

// Init asks the terminal whether it is dark or light, and shows images.
func (m pictured) Init() tea.Cmd {
	return tea.Batch(m.sharedView.Init(), tea.Raw(pixel.WatchScheme+pixel.Query))
}

func (m pictured) Update(msg tea.Msg) (tea.Model, tea.Cmd) {
	switch msg := msg.(type) {
	case uv.KittyGraphicsEvent:
		if string(msg.Payload) == "OK" {
			m.writer.allow()
			return m, tea.ClearScreen // the layout is another one now
		}
		return m, nil
	case uv.DarkColorSchemeEvent:
		m.writer.setScheme(pixel.Dark)
		return m, nil
	case uv.LightColorSchemeEvent:
		m.writer.setScheme(pixel.Light)
		return m, nil
	case tea.FocusMsg:
		m.writer.repaint()
		return m, nil
	case catchUpMsg:
		m.writer.refresh()
		return m, nil
	}
	_, cmd := m.sharedView.Update(msg)
	return m, tea.Batch(cmd, tea.Tick(catchUp, func(time.Time) tea.Msg { return catchUpMsg{} }))
}

func (m pictured) View() tea.View {
	v := m.sharedView.View()
	v.ReportFocus = true
	return v
}

func (v *sharedView) wantsPictures() bool {
	view, ok := v.view.(pictureView)
	return ok && view.WantsPictures()
}

func (v *sharedView) textSize() pixel.TextSize {
	if view, ok := v.view.(pictureView); ok {
		return view.TextSize()
	}
	return 0
}

func (v *sharedView) setPen(pen *picture.Pen) {
	v.mu.Lock()
	defer v.mu.Unlock()
	if view, ok := v.view.(pictureView); ok {
		view.SetPen(pen)
	}
}

func (v *sharedView) pictures() []picture.Picture {
	v.mu.Lock()
	defer v.mu.Unlock()
	if view, ok := v.view.(pictureView); ok {
		return view.Pictures()
	}
	return nil
}
