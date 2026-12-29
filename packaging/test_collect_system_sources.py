#!/usr/bin/env python3
# Whale Library - local ebook catalog and document exporter
# Copyright (c) 2026 BGV
# SPDX-License-Identifier: LicenseRef-MITNC-1.1
# Rights-Reserved: TDM reserved under EU 2019/790 Art. 4(3), subject to LICENSE
# See LICENSE and NOTICE for license and attribution.

import hashlib
import gzip
import importlib.util
import json
from pathlib import Path
import tarfile
import tempfile
import unittest
from unittest import mock


SPEC = importlib.util.spec_from_file_location("collect_system_sources", Path(__file__).with_name("collect-system-sources.py"))
MODULE = importlib.util.module_from_spec(SPEC)
SPEC.loader.exec_module(MODULE)


class NoticeTests(unittest.TestCase):
    def test_root_and_plugin_notices_are_byte_identical(self):
        root = Path(__file__).resolve().parent.parent
        self.assertEqual(
            (root / "NOTICE").read_bytes(),
            (root / "dsh-plugin" / "NOTICE").read_bytes(),
        )

    def test_gstreamer_bison_exception_notice_is_complete(self):
        notice = (Path(__file__).resolve().parent.parent / "NOTICE").read_text(encoding="utf-8")
        normalized = " ".join(notice.split())
        self.assertIn("GPL-3.0-or-later WITH Bison-exception-2.2", normalized)
        self.assertIn("Copyright (C) 1984, 1989-1990, 2000-2015, 2018-2021 Free Software Foundation, Inc.", normalized)
        self.assertIn(
            "As a special exception, you may create a larger work that contains part or all "
            "of the Bison parser skeleton and distribute that work under terms of your choice, "
            "so long as that work isn't itself a parser generator using the skeleton or a modified "
            "version thereof as a parser skeleton. Alternatively, if you modify or redistribute "
            "the parser skeleton itself, you may (at your option) remove this special exception, "
            "which will cause the skeleton and the resulting Bison output files to be licensed "
            "under the GNU General Public License without this special exception.",
            normalized,
        )
        self.assertIn(
            "This special exception was added by the Free Software Foundation in version 2.2 of Bison.",
            normalized,
        )

    def test_source_note_points_to_gstreamer_bison_evidence(self):
        source_note = (Path(__file__).resolve().parent.parent / "packaging" / "SOURCE.txt").read_text(encoding="utf-8")
        self.assertIn("packages/gstreamer1.0/1.24.2-1ubuntu0.3/bison-evidence/", source_note)
        self.assertIn("rebuilt-not-ubuntu-build-directory-originals", source_note)
        self.assertIn("buildinfo_sha256", source_note)
        self.assertIn("buildlog_sha256", source_note)
        self.assertIn("complete Bison special", source_note)
        self.assertIn("rebuilt/grammar.tab.h", source_note)


class SourceDescriptorTests(unittest.TestCase):
    def test_dsc_checksums_are_validated(self):
        with tempfile.TemporaryDirectory() as directory:
            root = Path(directory)
            payload = b"public upstream source\n"
            (root / "source.tar.xz").write_bytes(payload)
            checksum = hashlib.sha256(payload).hexdigest()
            (root / "package.dsc").write_text(
                "Source: public-package\nVersion: 1.0\nChecksums-Sha256:\n"
                f" {checksum} {len(payload)} source.tar.xz\n",
                encoding="utf-8",
            )
            source, version, files = MODULE.validate_source_directory(root)
            self.assertEqual((source, version), ("public-package", "1.0"))
            self.assertEqual(files["source.tar.xz"], checksum)
            self.assertIn("package.dsc", files)
            (root / "source.tar.xz").write_bytes(b"changed")
            with self.assertRaises(ValueError):
                MODULE.validate_source_directory(root)


GSTREAMER_VERSION = "1.24.2-1ubuntu0.3"
BUILDINFO_NAME = f"gstreamer1.0_{GSTREAMER_VERSION}_amd64.buildinfo"
BUILDLOG_NAME = f"buildlog_ubuntu-noble-amd64.gstreamer1.0_{GSTREAMER_VERSION}_BUILDING.txt.gz"


def write_fake_evidence(source_directory):
    evidence = source_directory / "bison-evidence"
    payloads = {
        "README.txt": b"Rebuilt parser evidence; not Ubuntu build-directory originals.\n",
        "rebuilt/gen_grammar.py": b"# reconstructed generator\n",
        "rebuilt/grammar.y": b"%define api.pure full\n%%\nstart: ;\n",
        "rebuilt/grammar.tab.c": b"/* rebuilt grammar.tab.c */\n",
        "rebuilt/grammar.tab.h": b"/* rebuilt grammar.tab.h */\n",
        f"official/{BUILDINFO_NAME}": b"Source: gstreamer1.0\nVersion: 1.24.2-1ubuntu0.3\n",
        f"official/{BUILDLOG_NAME}": b"official build log placeholder\n",
    }
    for name, data in payloads.items():
        path = evidence / name
        path.parent.mkdir(parents=True, exist_ok=True)
        path.write_bytes(data)
    provenance = {
        "source": "gstreamer1.0",
        "version": GSTREAMER_VERSION,
        "generated_files": {
            "origin": "rebuilt-not-ubuntu-build-directory-originals",
            "bison_version": "3.8.2",
            "bison_package_version": "2:3.8.2+dfsg-1ubuntu0.24.04.1",
            "command": "python3 gen_grammar.py grammar.tab.c grammar.tab.h grammar.y",
            "bison_command": "bison -d -v -ppriv_gst_parse_yy grammar.y -o grammar.tab.c",
        },
        "official_build": {
            "url": MODULE.GSTREAMER_BUILD_URL,
            "buildinfo_url": MODULE.GSTREAMER_BUILDINFO_URL,
            "buildinfo_sha256": hashlib.sha256(payloads[f"official/{BUILDINFO_NAME}"]).hexdigest(),
            "buildlog_url": MODULE.GSTREAMER_BUILDLOG_URL,
            "buildlog_sha256": hashlib.sha256(payloads[f"official/{BUILDLOG_NAME}"]).hexdigest(),
        },
        "files": {
            name: hashlib.sha256(data).hexdigest()
            for name, data in sorted(payloads.items())
        },
    }
    (evidence / "PROVENANCE.json").write_text(
        json.dumps(provenance, indent=2, sort_keys=True) + "\n", encoding="utf-8"
    )
    return provenance


class GStreamerEvidenceArchiveTests(unittest.TestCase):
    def test_collect_archives_evidence_with_verified_hashes(self):
        with tempfile.TemporaryDirectory() as temporary:
            root = Path(temporary)
            appdir = root / "AppDir"
            appdir.mkdir()
            source_directory = root / "source"
            source_directory.mkdir()
            payload = b"fake source package\n"
            (source_directory / "source.tar.xz").write_bytes(payload)
            checksum = hashlib.sha256(payload).hexdigest()
            (source_directory / "gstreamer.dsc").write_text(
                f"Source: gstreamer1.0\nVersion: {GSTREAMER_VERSION}\nChecksums-Sha256:\n"
                f" {checksum} {len(payload)} source.tar.xz\n",
                encoding="utf-8",
            )
            provenance = write_fake_evidence(source_directory)
            output = root / "system.tar.xz"
            cache = root / "cache"
            cache.mkdir()
            with mock.patch.object(
                MODULE, "package_set", return_value={("gstreamer1.0", GSTREAMER_VERSION): ["libgstreamer1.0-0"]}
            ), mock.patch.object(MODULE, "fetch_sources", return_value=source_directory):
                self.assertEqual(MODULE.collect(appdir, cache, output, "1.0.0"), 1)

            prefix = "whale-library-1.0.0-system-third-party"
            evidence_prefix = f"{prefix}/packages/gstreamer1.0/{GSTREAMER_VERSION}/bison-evidence"
            with tarfile.open(output, "r:xz") as archive:
                names = set(archive.getnames())
                self.assertIn(f"{evidence_prefix}/PROVENANCE.json", names)
                for name, expected in provenance["files"].items():
                    member = f"{evidence_prefix}/{name}"
                    self.assertIn(member, names)
                    data = archive.extractfile(member).read()
                    self.assertEqual(hashlib.sha256(data).hexdigest(), expected)
                archived_provenance = json.load(archive.extractfile(f"{evidence_prefix}/PROVENANCE.json"))
                self.assertEqual(
                    archived_provenance["generated_files"]["origin"],
                    "rebuilt-not-ubuntu-build-directory-originals",
                )

    def test_private_build_path_is_rejected_even_with_matching_hash(self):
        with tempfile.TemporaryDirectory() as temporary:
            source_directory = Path(temporary) / "source"
            source_directory.mkdir()
            write_fake_evidence(source_directory)
            generated = source_directory / "bison-evidence" / "rebuilt" / "grammar.tab.c"
            synthetic_private_path = b"/" + b"home" + b"/builder/private/grammar.y"
            generated.write_bytes(generated.read_bytes() + b"/* " + synthetic_private_path + b" */\n")
            provenance_path = source_directory / "bison-evidence" / "PROVENANCE.json"
            provenance = json.loads(provenance_path.read_text())
            provenance["files"]["rebuilt/grammar.tab.c"] = hashlib.sha256(generated.read_bytes()).hexdigest()
            provenance_path.write_text(json.dumps(provenance), encoding="utf-8")
            with self.assertRaisesRegex(ValueError, "private path"):
                MODULE.validate_gstreamer_bison_evidence(source_directory, GSTREAMER_VERSION)

    def test_missing_official_build_evidence_is_rejected(self):
        with tempfile.TemporaryDirectory() as temporary:
            source_directory = Path(temporary) / "source"
            source_directory.mkdir()
            provenance = write_fake_evidence(source_directory)
            official_name = f"official/{BUILDINFO_NAME}"
            (source_directory / "bison-evidence" / official_name).unlink()
            provenance_path = source_directory / "bison-evidence" / "PROVENANCE.json"
            provenance_path.write_text(json.dumps(provenance), encoding="utf-8")
            with self.assertRaisesRegex(ValueError, "missing GStreamer/Bison evidence file"):
                MODULE.validate_gstreamer_bison_evidence(source_directory, GSTREAMER_VERSION)

    def test_generated_file_checksum_mismatch_is_rejected(self):
        with tempfile.TemporaryDirectory() as temporary:
            source_directory = Path(temporary) / "source"
            source_directory.mkdir()
            write_fake_evidence(source_directory)
            generated = source_directory / "bison-evidence" / "rebuilt" / "grammar.tab.c"
            generated.write_bytes(generated.read_bytes() + b"/* changed without updating provenance */\n")
            with self.assertRaisesRegex(ValueError, "checksum mismatch"):
                MODULE.validate_gstreamer_bison_evidence(source_directory, GSTREAMER_VERSION)

    def test_matching_hash_does_not_make_unsafe_archive_name_valid(self):
        with tempfile.TemporaryDirectory() as temporary:
            source_directory = Path(temporary) / "source"
            source_directory.mkdir()
            provenance = write_fake_evidence(source_directory)
            escaped = source_directory / "escaped"
            escaped.write_bytes(b"outside evidence directory\n")
            provenance["files"]["../escaped"] = hashlib.sha256(escaped.read_bytes()).hexdigest()
            provenance_path = source_directory / "bison-evidence" / "PROVENANCE.json"
            provenance_path.write_text(json.dumps(provenance), encoding="utf-8")
            with self.assertRaisesRegex(ValueError, "unsafe GStreamer/Bison evidence path"):
                MODULE.validate_gstreamer_bison_evidence(source_directory, GSTREAMER_VERSION)

    def test_official_hash_fields_must_match_archived_file_manifest(self):
        with tempfile.TemporaryDirectory() as temporary:
            source_directory = Path(temporary) / "source"
            source_directory.mkdir()
            provenance = write_fake_evidence(source_directory)
            provenance["official_build"]["buildlog_sha256"] = "0" * 64
            provenance_path = source_directory / "bison-evidence" / "PROVENANCE.json"
            provenance_path.write_text(json.dumps(provenance), encoding="utf-8")
            with self.assertRaisesRegex(ValueError, "official GStreamer build metadata mismatch"):
                MODULE.validate_gstreamer_bison_evidence(source_directory, GSTREAMER_VERSION)

    def test_exact_bison_version_and_rebuild_command_are_required(self):
        with tempfile.TemporaryDirectory() as temporary:
            source_directory = Path(temporary) / "source"
            source_directory.mkdir()
            provenance = write_fake_evidence(source_directory)
            provenance["generated_files"]["bison_version"] = "3.8"
            provenance_path = source_directory / "bison-evidence" / "PROVENANCE.json"
            provenance_path.write_text(json.dumps(provenance), encoding="utf-8")
            with self.assertRaisesRegex(ValueError, "exact GStreamer/Bison rebuild metadata"):
                MODULE.validate_gstreamer_bison_evidence(source_directory, GSTREAMER_VERSION)

    def test_non_gstreamer_archive_layout_is_unchanged(self):
        with tempfile.TemporaryDirectory() as temporary:
            root = Path(temporary)
            appdir = root / "AppDir"
            appdir.mkdir()
            source_directory = root / "source"
            source_directory.mkdir()
            payload = b"ordinary source package\n"
            (source_directory / "source.tar.xz").write_bytes(payload)
            checksum = hashlib.sha256(payload).hexdigest()
            (source_directory / "ordinary.dsc").write_text(
                "Source: ordinary\nVersion: 2.0\nChecksums-Sha256:\n"
                f" {checksum} {len(payload)} source.tar.xz\n",
                encoding="utf-8",
            )
            output = root / "system.tar.xz"
            cache = root / "cache"
            cache.mkdir()
            with mock.patch.object(
                MODULE, "package_set", return_value={("ordinary", "2.0"): ["ordinary-bin"]}
            ), mock.patch.object(MODULE, "fetch_sources", return_value=source_directory):
                self.assertEqual(MODULE.collect(appdir, cache, output, "1.0.0"), 1)
            with tarfile.open(output, "r:xz") as archive:
                self.assertEqual(
                    set(archive.getnames()),
                    {
                        "whale-library-1.0.0-system-third-party/MANIFEST.json",
                        "whale-library-1.0.0-system-third-party/README.txt",
                        "whale-library-1.0.0-system-third-party/packages/ordinary/2.0/ordinary.dsc",
                        "whale-library-1.0.0-system-third-party/packages/ordinary/2.0/source.tar.xz",
                    },
                )


class GStreamerEvidenceRebuildTests(unittest.TestCase):
    def test_rebuild_uses_exact_bison_and_labels_generated_files(self):
        with tempfile.TemporaryDirectory() as temporary:
            root = Path(temporary)
            source_directory = root / "source"
            inputs = root / "inputs"
            source_directory.mkdir()
            inputs.mkdir()
            gen_grammar = inputs / "gen_grammar.py.in"
            gen_grammar.write_text(
                "import subprocess, sys, shlex\n"
                "cfile, hfile, yfile = sys.argv[1:4]\n"
                "args = ['-d', '-v', '-ppriv_gst_parse_yy', yfile, '-o', cfile]\n"
                "bison = [r'@BISON@'] + shlex.split(r'@BISON_ARGS@')\n"
                "subprocess.check_call(bison + args)\n",
                encoding="utf-8",
            )
            grammar = inputs / "grammar.y.in"
            grammar.write_text("@BISON_PURE_PARSER@\n%%\nstart: ;\n", encoding="utf-8")
            original = source_directory / f"gstreamer1.0_{GSTREAMER_VERSION.split('-')[0]}.orig.tar.xz"
            with tarfile.open(original, "w:xz") as archive:
                archive.add(gen_grammar, arcname="gstreamer-1.24.2/gst/parse/gen_grammar.py.in")
                archive.add(grammar, arcname="gstreamer-1.24.2/gst/parse/grammar.y.in")
            checksum = hashlib.sha256(original.read_bytes()).hexdigest()
            (source_directory / "gstreamer.dsc").write_text(
                f"Source: gstreamer1.0\nVersion: {GSTREAMER_VERSION}\nChecksums-Sha256:\n"
                f" {checksum} {original.stat().st_size} {original.name}\n",
                encoding="utf-8",
            )
            bison = root / "bison"
            bison.write_text(
                "#!/usr/bin/python3\n"
                "from pathlib import Path\n"
                "import sys\n"
                "if sys.argv[1:] == ['--version']:\n"
                "    print('bison (GNU Bison) 3.8.2')\n"
                "    raise SystemExit(0)\n"
                "cfile = Path(sys.argv[sys.argv.index('-o') + 1])\n"
                "cfile.write_text('/* Copyright (C) 1984, 1989-1990, 2000-2015, 2018-2021 Free Software Foundation, Inc. */\\n')\n"
                "cfile.with_suffix('.h').write_text('/* rebuilt header */\\n')\n"
                "cfile.with_suffix('.output').write_text('rebuilt report\\n')\n",
                encoding="utf-8",
            )
            bison.chmod(0o755)
            buildinfo = (
                f"Source: gstreamer1.0\nVersion: {GSTREAMER_VERSION}\n"
                "Installed-Build-Depends:\n bison (= 2:3.8.2+dfsg-1ubuntu0.24.04.1),\n"
            ).encode()
            buildlog = gzip.compress(
                b"Message: bison version 3.8.2 >= 2.4: YES\n"
                b"/usr/bin/python3 gst/parse/gen_grammar.py gst/parse/grammar.tab.c "
                b"gst/parse/grammar.tab.h gst/parse/grammar.y\n"
            )
            payloads = {
                MODULE.GSTREAMER_BUILDINFO_URL: buildinfo,
                MODULE.GSTREAMER_BUILDLOG_URL: buildlog,
            }
            with mock.patch.object(MODULE, "GSTREAMER_BUILDINFO_SHA256", hashlib.sha256(buildinfo).hexdigest()), mock.patch.object(
                MODULE, "GSTREAMER_BUILDLOG_SHA256", hashlib.sha256(buildlog).hexdigest()
            ):
                evidence = MODULE.rebuild_gstreamer_bison_evidence(
                    source_directory,
                    GSTREAMER_VERSION,
                    bison_executable=bison,
                    bison_package_version="2:3.8.2+dfsg-1ubuntu0.24.04.1",
                    fetcher=payloads.__getitem__,
                )
            provenance = json.loads((source_directory / "bison-evidence" / "PROVENANCE.json").read_text())
            self.assertEqual(
                provenance["generated_files"]["origin"],
                "rebuilt-not-ubuntu-build-directory-originals",
            )
            self.assertEqual(provenance["generated_files"]["bison_package_version"], "2:3.8.2+dfsg-1ubuntu0.24.04.1")
            self.assertEqual(provenance["official_build"]["buildinfo_sha256"], hashlib.sha256(buildinfo).hexdigest())
            self.assertEqual(provenance["official_build"]["buildlog_sha256"], hashlib.sha256(buildlog).hexdigest())
            self.assertTrue(any(name == "rebuilt/grammar.tab.c" for _, name in evidence))
            self.assertIn(
                "not Ubuntu build-directory originals",
                (source_directory / "bison-evidence" / "README.txt").read_text(),
            )


if __name__ == "__main__":
    unittest.main()
