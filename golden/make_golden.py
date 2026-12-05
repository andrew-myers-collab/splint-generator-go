"""Make the golden files from the original Python project.

Run from the repository root:  python golden/make_golden.py <path of the original splint-generator>
The script reads and runs the original. It does not write into the original folder.
"""
import contextlib
import io
import json
import shutil
import struct
import subprocess
import sys
import tempfile
from pathlib import Path

GOLDEN = Path(__file__).resolve().parent
INPUTS = GOLDEN / "inputs"

# A synthetic 23 x 11 x 7.5 mm box, 12 triangles with outward normals.
BOX = [(0, 0, 0), (23, 0, 0), (23, 11, 0), (0, 11, 0),
       (0, 0, 7.5), (23, 0, 7.5), (23, 11, 7.5), (0, 11, 7.5)]
FACES = [(0, 2, 1), (0, 3, 2), (4, 5, 6), (4, 6, 7), (0, 1, 5), (0, 5, 4),
         (1, 2, 6), (1, 6, 5), (2, 3, 7), (2, 7, 6), (3, 0, 4), (3, 4, 7)]

# name, category, arguments (the working directory is golden/inputs)
CASES = [
    ("check_finger_m", "clean", ["--check", "FINGER-M.json"]),
    ("check_wrist_s", "clean", ["--check", "WRIST-S.json"]),
    ("check_thumb_l", "clean", ["--check", "THUMB-L.json"]),
    ("check_val001", "defect", ["--check", "VAL001_key_of_other_type.json"]),
    ("check_val004", "defect", ["--check", "VAL004_wall_too_thick.json"]),
    ("check_val010", "defect", ["--check", "VAL010_forearm_too_small.json"]),
    ("check_val011", "defect", ["--check", "VAL011_finger_widens.json"]),
    ("check_val013", "defect", ["--check", "VAL013_slots_do_not_fit.json"]),
    ("check_val015", "defect", ["--check", "VAL015_vents_overlap.json"]),
    ("check_cross_many", "defect", ["--check", "edge_cross_many.json"]),
    ("check_thumb_vents", "defect", ["--check", "edge_thumb_vents.json"]),
    ("check_float_tip", "edge", ["--check", "edge_float_tip.json"]),
    ("check_bounds", "edge", ["--check", "edge_bounds.json"]),
    ("check_wrong_types", "edge", ["--check", "edge_wrong_types.json"]),
    ("check_bad_type", "edge", ["--check", "edge_bad_type.json"]),
    ("check_not_object", "edge", ["--check", "edge_not_object.json"]),
    ("check_repr", "edge", ["--check", "edge_repr.json"]),
    ("check_missing", "error", ["--check", "no_such_file.json"]),
    ("only_unknown", "error", ["--only", "NOPE"]),
    ("density_negative", "error", ["--density", "-1"]),
    ("mass_ascii", "mass", ["--mass", "box_ascii.stl"]),
    ("mass_binary_petg", "mass", ["--mass", "box_binary.stl", "--material", "PETG"]),
    ("mass_ascii_density", "mass", ["--mass", "box_ascii.stl", "--density", "2.5"]),
    ("mass_missing", "error", ["--mass", "no_such_file.stl"]),
]
RUN_CASES = [("run_all", "run", []), ("run_only_thumb_l", "run", ["--only", "THUMB-L"])]


def write_stl():
    tris = [[BOX[i] for i in f] for f in FACES]
    lines = ["solid box"]
    for t in tris:
        lines += ["  facet normal 0 0 0", "    outer loop"]
        lines += [f"      vertex {x} {y} {z}" for x, y, z in t]
        lines += ["    endloop", "  endfacet"]
    (INPUTS / "box_ascii.stl").write_text("\n".join(lines + ["endsolid box"]) + "\n", newline="\n")
    data = b"\0" * 80 + struct.pack("<I", len(tris))
    for t in tris:
        data += struct.pack("<12fH", 0, 0, 0, *[c for v in t for c in v], 0)
    (INPUTS / "box_binary.stl").write_bytes(data)


def run_cli(orig, args):
    r = subprocess.run([sys.executable, "-B", str(orig / "splint.py")] + args,
                       cwd=INPUTS, capture_output=True, text=True)
    return r.returncode, r.stdout


REAL_WRITE = []


def load(orig):
    """Import the original module once and keep its real write_presets."""
    sys.dont_write_bytecode = True
    if str(orig) not in sys.path:
        sys.path.insert(0, str(orig))
    import splint
    if not REAL_WRITE:
        REAL_WRITE.append(splint.write_presets)
    return splint


def run_main(orig, args):
    """Run main() of the original with the preset file sent to a temporary folder."""
    splint = load(orig)
    tmp = Path(tempfile.mkdtemp())
    real_write = REAL_WRITE[0]
    splint.HERE = tmp
    splint.write_presets = lambda: real_write(tmp / "presets" / "splint_presets.json")
    splint.find_openscad = lambda: None
    buf = io.StringIO()
    with contextlib.redirect_stdout(buf):
        code = splint.main(args)
    shutil.copyfile(tmp / "presets" / "splint_presets.json", GOLDEN / "presets_file.json")
    shutil.rmtree(tmp)
    return code, buf.getvalue()


def main():
    orig = Path(sys.argv[1]).resolve()
    write_stl()
    index = []
    for name, cat, args in CASES:
        code, out = run_cli(orig, args)
        (GOLDEN / f"{name}.out").write_text(out, newline="\n")
        index.append({"name": name, "category": cat, "args": args, "exit": code})
    for name, cat, args in RUN_CASES:
        code, out = run_main(orig, args)
        (GOLDEN / f"{name}.out").write_text(out, newline="\n")
        index.append({"name": name, "category": cat, "args": args, "exit": code})
    (GOLDEN / "cases.json").write_text(json.dumps(index, indent=2) + "\n", newline="\n")
    print(f"{len(index)} golden cases written")


if __name__ == "__main__":
    main()
