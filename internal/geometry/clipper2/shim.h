#ifndef CNC_CLIPPER2_SHIM_H
#define CNC_CLIPPER2_SHIM_H

#include <stddef.h>
#include <stdint.h>

#ifdef __cplusplus
extern "C" {
#endif

typedef struct {
  int64_t x;
  int64_t y;
} c2_point;

typedef struct {
  c2_point* points;
  size_t len;
} c2_path;

typedef struct {
  c2_path* paths;
  size_t len;
  c2_point* flat_points;
} c2_paths;

c2_paths c2_boolean_op(
    int clip_type,
    int fill_rule,
    const c2_paths* subjects,
    const c2_paths* clips);

c2_paths c2_offset_paths(
    const c2_paths* paths,
    double delta,
    int join_type,
    int end_type,
    double miter_limit);

void c2_free_paths(c2_paths paths);

#ifdef __cplusplus
}
#endif

#endif
