package prog

import (
	"context"
	"time"

	"github.com/fatih/color"
	"github.com/jedib0t/go-pretty/v6/progress"
	"github.com/jedib0t/go-pretty/v6/text"
	tsize "github.com/kopoli/go-terminal-size"
)

// tailReserve is the minimum display width reserved for the non-message tail of
// a progress line (separator, percentage, bar, value/time/ETA/speed stats).
//
// Example tail:
//
//	` ... 62.6% [####....] [557.00 MB in 1m59.903s; ~ETA: 1m13s; 4.65 MB/s]`
//
// Under-reserving this makes the full line wrap. go-pretty rewrites progress
// with CursorUp(N) assuming each tracker is one row; wrap desyncs that and
// floods the terminal with pinned PS lines + progress (see #850).
const tailReserve = 72

func New(formatter progress.UnitsFormatter) progress.Writer {
	pw := progress.NewWriter()
	pw.SetAutoStop(false)

	termWidth := 100
	if size, err := tsize.GetSize(); err == nil && size.Width > 0 {
		termWidth = size.Width
	}

	// Lay out message + bar within the remaining width so the full line fits
	// one terminal row even before go-pretty's terminal-width trim kicks in.
	usable := termWidth - tailReserve
	if usable < 20 {
		usable = 20
	}

	msgWidth := usable * 3 / 4
	trackerLen := usable - msgWidth
	if trackerLen < 8 {
		trackerLen = 8
		msgWidth = usable - trackerLen
		if msgWidth < 10 {
			msgWidth = 10
		}
	}

	pw.SetTrackerLength(trackerLen)
	pw.SetMessageWidth(msgWidth)
	pw.SetStyle(progress.StyleDefault)
	pw.SetTrackerPosition(progress.PositionRight)
	pw.SetUpdateFrequency(time.Millisecond * 100)
	pw.Style().Colors = progress.StyleColorsExample
	pw.Style().Colors.Message = text.Colors{text.FgBlue}
	pw.Style().Options.PercentFormat = "%4.1f%%"
	pw.Style().Visibility.TrackerOverall = true
	pw.Style().Visibility.ETA = true
	pw.Style().Visibility.ETAOverall = false
	pw.Style().Visibility.Speed = true
	pw.Style().Visibility.SpeedOverall = true
	pw.Style().Visibility.Pinned = true
	pw.Style().Options.TimeInProgressPrecision = time.Millisecond
	pw.Style().Options.SpeedOverallFormatter = formatter
	pw.Style().Options.ErrorString = color.RedString("failed!")
	pw.Style().Options.DoneString = color.GreenString("done!")

	return pw
}

func Wait(ctx context.Context, pw progress.Writer) {
	for pw.IsRenderInProgress() {
		select {
		case <-ctx.Done():
			return
		default:
			if pw.LengthActive() == 0 {
				pw.Stop()
			}
			time.Sleep(10 * time.Millisecond)
		}
	}
}
