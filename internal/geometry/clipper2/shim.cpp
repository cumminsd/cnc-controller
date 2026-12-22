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
  c2_paths out{nullptr, 0};
  if (in.empty()) {
    return out;
  }
  out.paths = static_cast<c2_path*>(std::calloc(in.size(), sizeof(c2_path)));
  if (!out.paths) {
    return out;
  }
  out.len = in.size();
  for (size_t i = 0; i < in.size(); ++i) {
    const auto& src = in[i];
    if (src.empty()) {
      continue;
    }
    out.paths[i].points = static_cast<c2_point*>(std::malloc(src.size() * sizeof(c2_point)));
    if (!out.paths[i].points) {
      c2_free_paths(out);
      return c2_paths{nullptr, 0};
    }
    out.paths[i].len = src.size();
    for (size_t j = 0; j < src.size(); ++j) {
      out.paths[i].points[j].x = src[j].x;
      out.paths[i].points[j].y = src[j].y;
    }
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
}

c2_paths c2_offset_paths(
    const c2_paths* paths,
    double delta,
    int join_type,
    int end_type,
    double miter_limit) {
  Clipper2Lib::Paths64 src = to_cpp_paths(paths);
  if (src.empty()) {
    return c2_paths{nullptr, 0};
  }
  Clipper2Lib::ClipperOffset offsetter(miter_limit);
  offsetter.AddPaths(
      src,
      static_cast<Clipper2Lib::JoinType>(join_type),
      static_cast<Clipper2Lib::EndType>(end_type));
  Clipper2Lib::Paths64 solution;
  offsetter.Execute(delta, solution);
  return to_c_paths(solution);
}

void c2_free_paths(c2_paths paths) {
  if (!paths.paths) {
    return;
  }
  for (size_t i = 0; i < paths.len; ++i) {
    std::free(paths.paths[i].points);
  }
  std::free(paths.paths);
}

}  // extern "C"
