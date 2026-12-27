#include "shim.h"

#include <cstdlib>
#include <cstring>

#include "clipper2/clipper.h"

// Compile core Clipper2 translation units directly with CGo so no external
// build system is required across Linux, macOS, Windows, and ARM64.
#include "../../../third_party/clipper2/src/clipper.engine.cpp"
#include "../../../third_party/clipper2/src/clipper.offset.cpp"

namespace {

Clipper2Lib::Paths64 to_cpp_paths(const c2_paths* in) {
  Clipper2Lib::Paths64 out;
  if (!in || !in->paths || in->len == 0) {
    return out;
  }
  out.reserve(in->len);
  for (size_t i = 0; i < in->len; ++i) {
    const c2_path& src = in->paths[i];
    if (!src.points || src.len == 0) {
      continue;
    }
    Clipper2Lib::Path64 p;
    p.reserve(src.len);
    for (size_t j = 0; j < src.len; ++j) {
      p.emplace_back(src.points[j].x, src.points[j].y);
    }
    out.push_back(std::move(p));
  }
  return out;
}

c2_paths to_c_paths(const Clipper2Lib::Paths64& in) {
  c2_paths out{nullptr, 0, nullptr};
  if (in.empty()) {
    return out;
  }
  size_t total_pts = 0;
  for (const auto& src : in) {
    total_pts += src.size();
  }
  out.paths = static_cast<c2_path*>(std::calloc(in.size(), sizeof(c2_path)));
  if (!out.paths) {
    return out;
  }
  if (total_pts > 0) {
    out.flat_points = static_cast<c2_point*>(std::malloc(total_pts * sizeof(c2_point)));
    if (!out.flat_points) {
      std::free(out.paths);
      return c2_paths{nullptr, 0, nullptr};
    }
  }
  out.len = in.size();
  size_t offset = 0;
  for (size_t i = 0; i < in.size(); ++i) {
    const auto& src = in[i];
    if (src.empty()) {
      continue;
    }
    c2_point* dst = out.flat_points + offset;
    out.paths[i].points = dst;
    out.paths[i].len = src.size();
    for (size_t j = 0; j < src.size(); ++j) {
      dst[j].x = src[j].x;
      dst[j].y = src[j].y;
    }
    offset += src.size();
  }
  return out;
}

}  // namespace

extern "C" {

c2_paths c2_boolean_op(
    int clip_type,
    int fill_rule,
    const c2_paths* subjects,
    const c2_paths* clips) {
  try {
    Clipper2Lib::Clipper64 clipper;
    Clipper2Lib::Paths64 subj = to_cpp_paths(subjects);
    Clipper2Lib::Paths64 clp = to_cpp_paths(clips);
    if (!subj.empty()) {
      clipper.AddSubject(subj);
    }
    if (!clp.empty()) {
      clipper.AddClip(clp);
    }
    Clipper2Lib::Paths64 solution;
    clipper.Execute(
        static_cast<Clipper2Lib::ClipType>(clip_type),
        static_cast<Clipper2Lib::FillRule>(fill_rule),
        solution);
    return to_c_paths(solution);
  } catch (...) {
    return c2_paths{nullptr, 0, nullptr};
  }
}

c2_paths c2_offset_paths(
    const c2_paths* paths,
    double delta,
    int join_type,
    int end_type,
    double miter_limit) {
  try {
    Clipper2Lib::Paths64 src = to_cpp_paths(paths);
    if (src.empty()) {
      return c2_paths{nullptr, 0, nullptr};
    }
    Clipper2Lib::ClipperOffset offsetter(miter_limit);
    offsetter.AddPaths(
        src,
        static_cast<Clipper2Lib::JoinType>(join_type),
        static_cast<Clipper2Lib::EndType>(end_type));
    Clipper2Lib::Paths64 solution;
    offsetter.Execute(delta, solution);
    return to_c_paths(solution);
  } catch (...) {
    return c2_paths{nullptr, 0, nullptr};
  }
}

void c2_free_paths(c2_paths paths) {
  std::free(paths.flat_points);
  std::free(paths.paths);
}

}  // extern "C"
