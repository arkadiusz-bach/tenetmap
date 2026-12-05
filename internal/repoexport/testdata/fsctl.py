"""Steps of the parity test of repo_export that touch files. EXPORT_TEST_DIR is a new directory for each side."""
import io
import os
import zipfile

import repo_export


def path(name):  # noqa: D103
    return os.path.join(os.environ["EXPORT_TEST_DIR"], name)


def put(name, text):
    target = path(name)
    os.makedirs(os.path.dirname(target), exist_ok=True)
    with open(target, "w", encoding="utf-8") as f:
        f.write(text)


def listing(name):
    root = path(name)
    out = []
    for folder, _dirs, files in sorted(os.walk(root)):
        for file in sorted(files):
            full = os.path.join(folder, file)
            with open(full, encoding="utf-8", newline="") as f:
                out.append([os.path.relpath(full, root), f.read()])
    return out


def zip_listing(contents, prefix=None):
    data = repo_export.zip_bytes(contents) if prefix is None else repo_export.zip_bytes(contents, prefix)
    with zipfile.ZipFile(io.BytesIO(data)) as archive:
        return [[info.filename, list(info.date_time), info.compress_type, info.external_attr >> 16,
                 archive.read(info).decode("utf-8")] for info in archive.infolist()]
