package pages

import (
	"github.com/egoist/mygo/ui"

	"github.com/woxQAQ/febuildergba-mygo/internal/applog"
	"github.com/woxQAQ/febuildergba-mygo/internal/pages/logviewer"
)

// LogViewer owns a log tool window's page. The buffer is shared with the
// logging workers, so the view reads snapshots and keeps only its own filters.
type LogViewer struct {
	page *logviewer.Page
}

func NewLogViewer(source *applog.RingBuffer) *LogViewer {
	return &LogViewer{
		page: logviewer.New(source),
	}
}

func (viewer *LogViewer) View(c *ui.Context) {
	viewer.page.View(c)
}
