# The picture behind the app

A PNG, JPEG, WebP or GIF of the user's own can replace every theme's ground
(#667). The user's side of it is in
[look and feel](../look-and-feel.md#a-picture-of-your-own); a moving
background comes from an animated GIF, drawn by MixMusic itself, with no
video decoder and no web view (#668).

- **The copy** (`internal/ownbg`, `internal/app/ownbackground.go`): `Import`
  sniffs the file's content, checks its size (300 MB) and its pixels
  (80,000,000) from its header, and decodes it as it reads: a still through
  the standard decoders, a GIF frame by frame (`readGIF` walks its blocks and
  has the standard library decode each frame alone, `eachFrame` lays them on
  the picture they share as their disposal says), so that never more than the
  picture and one frame are in memory. It keeps one file in the data folder's
  `background/`, under a new name each time: a still scaled to fit 2560 by
  1440, as a JPEG, or a PNG where it has clear parts; a GIF as a GIF of every
  frame, scaled further until its decoded frames take 128 MB at most, else
  refused. The Settings part of a backup holds the folder
  (`backup.Settings`), so a restore swaps the picture with the settings that
  name it. A name in `settings.json` that isn't a copy's (`settings.Background`)
  is forgotten as the settings load.
- **The drawing** (`ownbg.Copy.Render`): a copy is drawn once for a window
  size (rounded up to 64 DIPs), blur, contrast, brightness, fit and focal
  point. The part the fit chooses is scaled, brightened and contrasted by a
  table, and blurred by three box passes. A blurred picture is drawn at
  `1/k` of the window, with `k` from the blur (`layoutOf`), as it has no
  detail the GPU's stretch can't give it; a still is never drawn larger than
  the window, nor than it has pixels. A GIF's frames are drawn beside the main
  thread, the first at once, and never take more than 128 MB together. The
  lightest and the darkest colours of a 48-pixel thumbnail of each frame come
  back with it, for the readability floor.
- **The ground** (`ownground.go`): `groundPaintOf` asks `ownPaint` before the
  theme's effects, after the now playing ground. The closure it returns paints
  the bitmap (one `ui.Bitmap`, updated for each GIF frame), then the theme's
  ground colour at the dim. `frameClock` (`frameclock.go`), shared with the GIF
  covers of #569, picks the frame due by the painter's time and asks with
  `After` for the next, so a hidden or minimized window paints nothing and its
  GIF stands still, and no page is built again for a frame. Under reduced motion
  the first frame holds and a new picture shows without its fade. The dim is the
  setting, or the least that has `groundInks.readOn` true for the muted text
  over the picture's lightest colour (darkest in a light theme), found by
  bisection as `groundReadable` does.
- **The panels** (`panelFill`): the sidebar, the side panel, the player bar,
  the search box and the dialogs without a blur material fill with their colour
  over the ground, at the `Panels` share, while the picture shows.
- **Cost:** a still is one bitmap stretched over the window, as the lights of
  Aurora are (#325); `BenchmarkGroundPicture` times the home page over a still
  and a GIF beside `BenchmarkGround`.
