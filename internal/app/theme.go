package app

import (
	s "github.com/egoist/mygo/style"
	"github.com/egoist/mygo/ui"
)

var (
	// Netflix-inspired obsidian dark palette with signature crimson accent
	colAppBg      = s.RGB(10, 11, 15)
	colNavBg      = s.RGBA(12, 13, 18, 0.94)
	colPanelBg    = s.RGB(17, 19, 26)
	colCardBg     = s.RGB(24, 27, 36)
	colCardHover  = s.RGB(34, 38, 51)
	colModalBg    = s.RGB(20, 22, 30)
	colStageBg    = s.RGB(4, 5, 8)
	colPosterBg   = s.RGB(28, 32, 44)
	colBorder     = s.RGB(40, 45, 60)
	colBorderSub  = s.RGBA(255, 255, 255, 0.08)
	colAccent     = s.RGB(229, 9, 20)
	colAccentHov  = s.RGB(246, 26, 37)
	colAccentSoft = s.RGBA(229, 9, 20, 0.22)
	colIndigo     = s.RGB(99, 102, 241)
	colIndigoSoft = s.RGBA(99, 102, 241, 0.22)
	colTextPri    = s.RGB(244, 246, 251)
	colTextSec    = s.RGB(196, 202, 214)
	colTextMuted  = s.RGB(138, 146, 164)
	colAccentLbl  = s.RGB(252, 129, 135)
	colGreen      = s.RGB(34, 197, 94)
	colGreenPill  = s.RGBA(20, 83, 45, 0.80)
	colAmber      = s.RGB(245, 158, 11)
	colAmberPill  = s.RGBA(120, 53, 15, 0.80)
	colDanger     = s.RGB(239, 68, 68)
	colDangerPill = s.RGBA(127, 29, 29, 0.80)
	colHudBg      = s.RGBA(10, 11, 15, 0.86)
	colYTRed      = s.RGB(255, 0, 51)
	colYTMenuBg   = s.RGBA(20, 20, 24, 0.94)
	colGlassBg    = s.RGBA(255, 255, 255, 0.14)
	colGlassHov   = s.RGBA(255, 255, 255, 0.24)
	colWhite      = s.RGB(255, 255, 255)
	colBlack      = s.RGB(12, 13, 18)

	// Typography tokens
	stBrand     = s.Of(s.FontSize(17), s.FontWeight(s.Bold), s.TextColor(colAccent), s.LetterSpacing(0.8))
	stHeroTitle = s.Of(s.FontSize(34), s.FontWeight(s.Bold), s.TextColor(colWhite), s.LineHeight(1.12))
	stPageTitle = s.Of(s.FontSize(24), s.FontWeight(s.Bold), s.TextColor(colTextPri))
	stRowTitle  = s.Of(s.FontSize(17), s.FontWeight(s.Semibold), s.TextColor(colTextPri))
	stTitle     = s.Of(s.FontSize(18), s.FontWeight(s.Semibold), s.TextColor(colTextPri))
	stHeading   = s.Of(s.FontSize(14), s.FontWeight(s.Semibold), s.TextColor(colTextPri))
	stCardTitle = s.Of(s.FontSize(13), s.FontWeight(s.Semibold), s.TextColor(colTextPri))
	stBody      = s.Of(s.FontSize(13), s.FontWeight(s.Regular), s.TextColor(colTextSec), s.LineHeight(1.45))
	stMuted     = s.Of(s.FontSize(11.5), s.FontWeight(s.Regular), s.TextColor(colTextMuted))
	stSmall     = s.Of(s.FontSize(11), s.FontWeight(s.Medium), s.TextColor(colTextSec))
	stMono      = s.Of(s.FontSize(12), s.Font("Menlo"), s.TextColor(colTextPri))
	stErr       = s.Of(s.FontSize(12.5), s.FontWeight(s.Medium), s.TextColor(colDanger))
	stScore     = s.Of(s.FontSize(11.5), s.FontWeight(s.Semibold), s.TextColor(colGreen))
	stAccentLbl = s.Of(s.FontSize(11.5), s.FontWeight(s.Medium), s.TextColor(colAccentLbl))

	// Button presets
	stBtnBase = s.Of(
		s.Padding(6, 12), s.Radius(6), s.FontSize(12.5), s.FontWeight(s.Medium),
		s.NoShrink(true), s.Cursor(s.CursorPointer),
	)
	stBtnPrimary = s.Of(
		stBtnBase,
		s.Background(colAccent), s.TextColor(colWhite), s.BorderWidth(0),
		s.Hover(s.Background(colAccentHov)),
	)
	stBtnWhite = s.Of(
		s.Padding(10, 22), s.Radius(6), s.FontSize(14), s.FontWeight(s.Semibold),
		s.NoShrink(true), s.Cursor(s.CursorPointer),
		s.Background(colWhite), s.TextColor(colBlack), s.BorderWidth(0),
		s.Hover(s.Background(s.RGB(230, 232, 238))),
	)
	stBtnGlass = s.Of(
		s.Padding(10, 18), s.Radius(6), s.FontSize(14), s.FontWeight(s.Semibold),
		s.NoShrink(true), s.Cursor(s.CursorPointer),
		s.Background(colGlassBg), s.TextColor(colWhite), s.BorderWidth(1), s.BorderColor(s.RGBA(255, 255, 255, 0.22)),
		s.Hover(s.Background(colGlassHov)),
	)
	stBtnSecondary = s.Of(
		stBtnBase,
		s.Background(colCardBg), s.TextColor(colTextPri), s.BorderWidth(1), s.BorderColor(colBorder),
		s.Hover(s.Background(colCardHover)),
	)
	stBtnGhost = s.Of(
		stBtnBase,
		s.Background(s.Transparent), s.TextColor(colTextPri), s.BorderWidth(0),
		s.Hover(s.Background(colCardBg)),
	)
	stBtnDanger = s.Of(
		stBtnBase,
		s.Background(colDangerPill), s.TextColor(colWhite), s.BorderWidth(1), s.BorderColor(colDanger),
		s.Hover(s.Background(colDanger)),
	)

	// Elevation shadows
	cardShadow = s.BoxShadow{X: 0, Y: 10, Blur: 24, Spread: 0, Color: s.RGBA(0, 0, 0, 0.55)}

	// Cinematic vignettes
	heroBottomGrad = ui.LinearGradient{
		Angle: 180,
		Stops: []ui.GradientStop{
			{Color: s.RGBA(10, 11, 15, 0.08), At: 0.0},
			{Color: s.RGBA(10, 11, 15, 0.40), At: 0.48},
			{Color: s.RGBA(10, 11, 15, 0.92), At: 0.84},
			{Color: colAppBg, At: 1.0},
		},
	}
	heroLeftGrad = ui.LinearGradient{
		Angle: 90,
		Stops: []ui.GradientStop{
			{Color: s.RGBA(10, 11, 15, 0.92), At: 0.0},
			{Color: s.RGBA(10, 11, 15, 0.58), At: 0.42},
			{Color: s.RGBA(10, 11, 15, 0.0), At: 0.82},
		},
	}
	modalBannerGrad = ui.LinearGradient{
		Angle: 180,
		Stops: []ui.GradientStop{
			{Color: s.RGBA(20, 22, 30, 0.15), At: 0.0},
			{Color: s.RGBA(20, 22, 30, 0.65), At: 0.65},
			{Color: colModalBg, At: 1.0},
		},
	}
	cardBottomGrad = ui.LinearGradient{
		Angle: 180,
		Stops: []ui.GradientStop{
			{Color: s.RGBA(0, 0, 0, 0.0), At: 0.0},
			{Color: s.RGBA(0, 0, 0, 0.35), At: 0.55},
			{Color: s.RGBA(10, 11, 15, 0.95), At: 1.0},
		},
	}
	ytTopScrimGrad = ui.LinearGradient{
		Angle: 180,
		Stops: []ui.GradientStop{
			{Color: s.RGBA(0, 0, 0, 0.80), At: 0.0},
			{Color: s.RGBA(0, 0, 0, 0.36), At: 0.55},
			{Color: s.RGBA(0, 0, 0, 0.0), At: 1.0},
		},
	}
	ytBottomScrimGrad = ui.LinearGradient{
		Angle: 180,
		Stops: []ui.GradientStop{
			{Color: s.RGBA(0, 0, 0, 0.0), At: 0.0},
			{Color: s.RGBA(0, 0, 0, 0.38), At: 0.38},
			{Color: s.RGBA(0, 0, 0, 0.88), At: 1.0},
		},
	}
)

// CustomDarkTheme returns the Netflix-inspired dark theme for MyGo native UI.
func CustomDarkTheme() *ui.Theme {
	t := ui.DarkTheme()
	t.Background = colAppBg
	t.Surface = colCardBg
	t.SurfaceHover = colCardHover
	t.SurfacePressed = colBorder
	t.Border = colBorder
	t.Text = colTextPri
	t.TextMuted = colTextMuted
	t.Accent = colAccent
	t.AccentHover = colAccentHov
	t.AccentText = colWhite
	t.Danger = colDanger
	t.Success = colGreen
	t.FontSize = 13
	return t
}
