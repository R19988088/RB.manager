#pragma once
#include <wchar.h>

#ifdef __cplusplus
extern "C" {
#endif

int gd_startup(void);

void *gd_graphics(void *hdc);
void gd_free_graphics(void *g);

void *gd_solid(unsigned int argb);
void gd_free_brush(void *b);
void *gd_linear(float x, float y, float w, float h, unsigned int c1, unsigned int c2, int vertical);

void *gd_pen(unsigned int argb, float width);
void gd_free_pen(void *p);

void gd_fill_rect(void *g, void *b, float x, float y, float w, float h);
void gd_fill_round(void *g, void *b, float x, float y, float w, float h, float r);
void gd_stroke_round(void *g, void *p, float x, float y, float w, float h, float r);
void gd_fill_circle(void *g, void *b, float cx, float cy, float r);
void gd_fill_triangle(void *g, void *b, float x1, float y1, float x2, float y2, float x3, float y3);
void gd_draw_line(void *g, void *p, float x1, float y1, float x2, float y2);
void gd_clear(void *g, unsigned int argb);

void *gd_font(const wchar_t *family, float size, int bold);
void gd_free_font(void *f);
void gd_text(void *g, void *f, void *b, const wchar_t *s, float x, float y, float w, float h,
             int align, int valign);
void gd_measure(void *g, void *f, const wchar_t *s, float *ow, float *oh);

void *gd_image(const unsigned char *bgra, int w, int h);
void gd_free_image(void *im);
void gd_draw_image(void *g, void *im, float x, float y, float w, float h);
void gd_draw_image_fast(void *g, void *im, float x, float y, float w, float h);

void gd_clip_round(void *g, float x, float y, float w, float h, float r);
void gd_reset_clip(void *g);

#ifdef __cplusplus
}
#endif
