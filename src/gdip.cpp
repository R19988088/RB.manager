#include "gdip.h"

#include <windows.h>
#include <gdiplus.h>

using namespace Gdiplus;

static inline int gmin(int a, int b) { return a < b ? a : b; }
static inline int gmax(int a, int b) { return a > b ? a : b; }

static ULONG_PTR g_token = 0;

extern "C" int gd_startup(void) {
    GdiplusStartupInput input;
    return (int)GdiplusStartup(&g_token, &input, NULL);
}

extern "C" void *gd_graphics(void *hdc) {
    Graphics *g = new Graphics((HDC)hdc);
    g->SetSmoothingMode(SmoothingModeAntiAlias);
    g->SetTextRenderingHint(TextRenderingHintAntiAlias);
    g->SetInterpolationMode(InterpolationModeHighQualityBicubic);
    g->SetPixelOffsetMode(PixelOffsetModeHalf);
    g->SetCompositingQuality(CompositingQualityDefault);
    return g;
}

extern "C" void gd_free_graphics(void *p) { delete (Graphics *)p; }

extern "C" void *gd_solid(unsigned int argb) { return new SolidBrush(Color(argb)); }
extern "C" void gd_free_brush(void *b) { delete (Brush *)b; }

extern "C" void *gd_linear(float x, float y, float w, float h, unsigned int c1, unsigned int c2,
                           int vertical) {
    LinearGradientMode mode = vertical ? LinearGradientModeVertical : LinearGradientModeHorizontal;
    return new LinearGradientBrush(RectF(x, y, w, h), Color(c1), Color(c2), mode);
}

extern "C" void *gd_pen(unsigned int argb, float width) {
    Pen *p = new Pen(Color(argb), width);
    p->SetLineJoin(LineJoinRound);
    p->SetStartCap(LineCapRound);
    p->SetEndCap(LineCapRound);
    return p;
}
extern "C" void gd_free_pen(void *p) { delete (Pen *)p; }

extern "C" void gd_fill_rect(void *g, void *b, float x, float y, float w, float h) {
    ((Graphics *)g)->FillRectangle((Brush *)b, x, y, w, h);
}

static void roundRect(GraphicsPath &path, float x, float y, float w, float h, float r) {
    float d = r * 2;
    if (d > w) d = w;
    if (d > h) d = h;
    if (d <= 0) {
        path.AddRectangle(RectF(x, y, w, h));
        return;
    }
    path.AddArc(x, y, d, d, 180, 90);
    path.AddArc(x + w - d, y, d, d, 270, 90);
    path.AddArc(x + w - d, y + h - d, d, d, 0, 90);
    path.AddArc(x, y + h - d, d, d, 90, 90);
    path.CloseFigure();
}

extern "C" void gd_fill_round(void *g, void *b, float x, float y, float w, float h, float r) {
    if (w <= 0 || h <= 0) return;
    GraphicsPath path;
    roundRect(path, x, y, w, h, r);
    ((Graphics *)g)->FillPath((Brush *)b, &path);
}

extern "C" void gd_stroke_round(void *g, void *p, float x, float y, float w, float h, float r) {
    if (w <= 0 || h <= 0) return;
    GraphicsPath path;
    roundRect(path, x, y, w, h, r);
    ((Graphics *)g)->DrawPath((Pen *)p, &path);
}

extern "C" void gd_fill_circle(void *g, void *b, float cx, float cy, float r) {
    ((Graphics *)g)->FillEllipse((Brush *)b, cx - r, cy - r, r * 2, r * 2);
}

extern "C" void gd_fill_triangle(void *g, void *b, float x1, float y1, float x2, float y2,
                                 float x3, float y3) {
    PointF pts[3] = {PointF(x1, y1), PointF(x2, y2), PointF(x3, y3)};
    ((Graphics *)g)->FillPolygon((Brush *)b, pts, 3);
}

extern "C" void gd_draw_line(void *g, void *p, float x1, float y1, float x2, float y2) {
    ((Graphics *)g)->DrawLine((Pen *)p, x1, y1, x2, y2);
}

extern "C" void gd_clear(void *g, unsigned int argb) { ((Graphics *)g)->Clear(Color(argb)); }

extern "C" void *gd_font(const wchar_t *family, float size, int bold) {
    FontFamily ff(family);
    if (!ff.IsAvailable()) {
        FontFamily fallback(L"Microsoft YaHei UI");
        if (fallback.IsAvailable()) {
            return new Font(&fallback, size, bold ? FontStyleBold : FontStyleRegular, UnitPixel);
        }
        return new Font(L"Arial", size, bold ? FontStyleBold : FontStyleRegular, UnitPixel);
    }
    return new Font(&ff, size, bold ? FontStyleBold : FontStyleRegular, UnitPixel);
}

extern "C" void gd_free_font(void *f) { delete (Font *)f; }

extern "C" void gd_text(void *g, void *f, void *b, const wchar_t *s, float x, float y, float w,
                        float h, int align, int valign) {
    if (!s || !s[0]) return;
    StringFormat fmt;
    fmt.SetAlignment((StringAlignment)align);
    fmt.SetLineAlignment((StringAlignment)valign);
    fmt.SetTrimming(StringTrimmingEllipsisCharacter);
    fmt.SetFormatFlags(StringFormatFlagsNoWrap);
    ((Graphics *)g)->DrawString(s, -1, (Font *)f, RectF(x, y, w, h), &fmt, (Brush *)b);
}

extern "C" void gd_measure(void *g, void *f, const wchar_t *s, float *ow, float *oh) {
    if (!s || !s[0]) {
        if (ow) *ow = 0;
        if (oh) *oh = 0;
        return;
    }
    RectF box;
    RectF layout(0, 0, 4096, 256);
    StringFormat fmt;
    fmt.SetFormatFlags(StringFormatFlagsNoWrap);
    ((Graphics *)g)->MeasureString(s, -1, (Font *)f, layout, &fmt, &box);
    if (ow) *ow = box.Width;
    if (oh) *oh = box.Height;
}

extern "C" void *gd_image(const unsigned char *bgra, int w, int h) {
    Bitmap *bmp = new Bitmap(w, h, PixelFormat32bppARGB);
    if (!bmp) return NULL;
    Rect rc(0, 0, w, h);
    BitmapData bd;
    if (bmp->LockBits(&rc, ImageLockModeWrite, PixelFormat32bppARGB, &bd) != Ok) {
        delete bmp;
        return NULL;
    }
    for (int y = 0; y < h; y++) {
        memcpy((unsigned char *)bd.Scan0 + (size_t)y * bd.Stride, bgra + (size_t)y * w * 4,
               (size_t)w * 4);
    }
    bmp->UnlockBits(&bd);
    return bmp;
}

extern "C" void gd_free_image(void *im) { delete (Bitmap *)im; }

extern "C" void gd_draw_image(void *g, void *im, float x, float y, float w, float h) {
    ((Graphics *)g)->DrawImage((Image *)im, x, y, w, h);
}

// gd_draw_image_fast skips the high-quality resampling used for covers. The blurred
// backdrop is already soft, so bilinear looks identical and costs a fraction.
extern "C" void gd_draw_image_fast(void *g, void *im, float x, float y, float w, float h) {
    Graphics *gr = (Graphics *)g;
    InterpolationMode old = gr->GetInterpolationMode();
    gr->SetInterpolationMode(InterpolationModeBilinear);
    gr->DrawImage((Image *)im, x, y, w, h);
    gr->SetInterpolationMode(old);
}

extern "C" void gd_clip_round(void *g, float x, float y, float w, float h, float r) {
    GraphicsPath path;
    roundRect(path, x, y, w, h, r);
    ((Graphics *)g)->SetClip(&path, CombineModeIntersect);
}

extern "C" void gd_reset_clip(void *g) { ((Graphics *)g)->ResetClip(); }
