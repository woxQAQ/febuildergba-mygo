package components

import (
	"image"

	"github.com/egoist/mygo/style"
	"github.com/egoist/mygo/ui"

	"github.com/woxQAQ/febuildergba-mygo/game/portrait"
	"github.com/woxQAQ/febuildergba-mygo/game/records"
	"github.com/woxQAQ/febuildergba-mygo/game/sprite"
)

// ThumbnailSources names the editors a thumbnail reads. A page passes the current
// session's editors, so the component never holds the assembled session.
type ThumbnailSources struct {
	Records   *records.Editor
	Portraits *portrait.Editor
	Sprites   *sprite.Reader
}

// Thumbnails caches decoded images, never build-scoped UI elements. Resource
// stamps invalidate both successful and failed reads after document/layout edits.
type Thumbnails struct {
	sources    ThumbnailSources
	portraits  map[int]portraitThumbnail
	standing   map[int]spriteThumbnail
	weapons    map[int]spriteThumbnail
	affinities map[int]spriteThumbnail
}
type portraitThumbnail struct {
	selection records.PortraitSelection
	thumbnail Thumbnail
}
type spriteThumbnail struct {
	source    sprite.Preview
	thumbnail Thumbnail
}
type Thumbnail struct {
	bitmap *ui.Bitmap
	width  float32
	height float32
	err    error
}

func thumbnail(bitmap *image.RGBA, err error) Thumbnail {
	result := Thumbnail{
		err: err,
	}
	if bitmap != nil {
		result.bitmap = ui.NewBitmap(bitmap)
		result.bitmap.Pixelated()
		result.width = float32(bitmap.Bounds().Dx())
		result.height = float32(bitmap.Bounds().Dy())
	}
	return result
}

func (t *Thumbnails) prepare(sources ThumbnailSources) {
	if t.sources != sources {
		*t = Thumbnails{
			sources:    sources,
			portraits:  make(map[int]portraitThumbnail),
			standing:   make(map[int]spriteThumbnail),
			weapons:    make(map[int]spriteThumbnail),
			affinities: make(map[int]spriteThumbnail),
		}
	}
}

func (t *Thumbnails) Portrait(sources ThumbnailSources, id int) Thumbnail {
	t.prepare(sources)
	if cached, ok := t.portraits[id]; ok &&
		cached.selection.Current(sources.Records) {
		return cached.thumbnail
	}
	selection, err := sources.Records.Portrait(records.Units, id)
	var bitmap *image.RGBA
	if err == nil && !selection.Inherited && selection.Ref.ID != 0 {
		preview, previewErr := sources.Portraits.Preview(selection)
		err = previewErr
		if err == nil {
			bitmap, err = preview.Mini.Image, preview.MiniErr
			if bitmap == nil {
				bitmap, err = preview.Main.Image, preview.MainErr
			}
		}
	}
	result := thumbnail(bitmap, err)
	t.portraits[id] = portraitThumbnail{selection, result}
	return result
}

func (t *Thumbnails) Standing(sources ThumbnailSources, id int) Thumbnail {
	t.prepare(sources)
	if cached, ok := t.standing[id]; ok &&
		cached.source.Current(sources.Sprites) {
		return cached.thumbnail
	}
	value, err := sources.Records.Value(records.Classes, id, "map_sprite")
	source := sources.Sprites.Standing(int(value))
	if err != nil {
		source.Image = nil
		source.Err = err
	}
	result := thumbnail(visiblePixels(source.Image), source.Err)
	t.standing[id] = spriteThumbnail{source, result}
	return result
}

func (t *Thumbnails) Weapon(sources ThumbnailSources, id int) Thumbnail {
	t.prepare(sources)
	if cached, ok := t.weapons[id]; ok &&
		cached.source.Current(sources.Sprites) {
		return cached.thumbnail
	}
	source := sources.Sprites.Weapon(id)
	result := thumbnail(source.Image, source.Err)
	t.weapons[id] = spriteThumbnail{source, result}
	return result
}

func (t *Thumbnails) Affinity(sources ThumbnailSources, id int) Thumbnail {
	t.prepare(sources)
	if cached, ok := t.affinities[id]; ok &&
		cached.source.Current(sources.Sprites) {
		return cached.thumbnail
	}
	source := sources.Sprites.Affinity(id)
	result := thumbnail(source.Image, source.Err)
	t.affinities[id] = spriteThumbnail{source, result}
	return result
}

func (t Thumbnail) View(size float32, label string) {
	ui.Row().
		Style(style.Width(size), style.Height(size), style.NoShrink(true), style.Justify(style.Center), style.Align(style.Center)).
		Children(func() {
			if t.bitmap != nil {
				scale := min(float32(1), size/t.width, size/t.height)
				ui.Image(t.bitmap).
					Style(style.Width(t.width*scale), style.Height(t.height*scale)).
					Label(label)
			} else {
				help := label
				if t.err != nil {
					help += "\n" + ErrorText(t.err)
				}
				ui.Text("—").
					Style(style.TextColor(style.Palette.TextMuted)).
					Label(label).
					Tooltip(help)
			}
		})
}

// visiblePixels removes the transparent canvas around a standing frame.
func visiblePixels(bitmap *image.RGBA) *image.RGBA {
	if bitmap == nil {
		return nil
	}
	var bounds image.Rectangle
	for y := bitmap.Bounds().Min.Y; y < bitmap.Bounds().Max.Y; y++ {
		for x := bitmap.Bounds().Min.X; x < bitmap.Bounds().Max.X; x++ {
			if bitmap.RGBAAt(x, y).A != 0 {
				bounds = bounds.Union(image.Rect(x, y, x+1, y+1))
			}
		}
	}
	if bounds.Empty() {
		return nil
	}
	return bitmap.SubImage(bounds).(*image.RGBA)
}

// Inline uses only the image's visible width and at most one text row of height.
func (t Thumbnail) Inline(height float32, label string) {
	if !t.Available() {
		return
	}
	scale := min(float32(1), height/t.height)
	ui.Image(t.bitmap).
		Style(style.Width(t.width*scale), style.Height(t.height*scale), style.NoShrink(true)).
		Label(label)
}

func (t Thumbnail) Available() bool {
	return t.bitmap != nil
}
