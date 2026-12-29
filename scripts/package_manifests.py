"""Generate Homebrew Cask and WinGet manifests from a verified SHA256SUMS file.

Manifests are written outside dist/ so release asset verification in
publish-release.py continues to enforce the exact binary archive set.
"""
import argparse
from pathlib import Path
import re

SEMVER_TAG_RE = re.compile(r"^v(\d+\.\d+\.\d+)(?:-([A-Za-z0-9.-]+))?$")
SHA256_LINE_RE = re.compile(r"^([0-9a-fA-F]{64})\s+\*?(?:\./)?([^\s/\\]+)\s*$")


def parse_version_tag(tag):
    match = SEMVER_TAG_RE.fullmatch(tag.strip())
    if not match:
        raise ValueError(f"Invalid release tag {tag!r}: expected vX.Y.Z or vX.Y.Z-rc.N")
    return match.group(1), match.group(2) or ""


def parse_sha256sums(text):
    digests = {}
    for raw in text.splitlines():
        line = raw.strip()
        if not line:
            continue
        match = SHA256_LINE_RE.fullmatch(line)
        if not match:
            raise ValueError(f"Malformed SHA256SUMS line: {raw!r}")
        digest, name = match.group(1).lower(), match.group(2)
        if name in {".", ".."}:
            raise ValueError(f"Malformed SHA256SUMS line: {raw!r}")
        if name in digests:
            raise ValueError(f"Duplicate asset in SHA256SUMS: {name}")
        digests[name] = digest
    if not digests:
        raise ValueError("SHA256SUMS is empty")
    return digests


def require_release_digests(tag, digests):
    needed = {
        "darwin_arm64": f"viff-{tag}-darwin-arm64.dmg",
        "darwin_amd64": f"viff-{tag}-darwin-amd64.dmg",
        "windows_setup": f"viff-{tag}-windows-amd64-setup.exe",
    }
    resolved = {}
    for key, filename in needed.items():
        if filename not in digests:
            raise ValueError(f"Missing required digest in SHA256SUMS: {filename}")
        resolved[key] = digests[filename]
    return resolved


def render_homebrew_cask(tag, digests, repo="1lck/viff"):
    numeric, prerelease = parse_version_tag(tag)
    cask_version = f"{numeric}-{prerelease}" if prerelease else numeric
    sums = require_release_digests(tag, digests)
    return (
        'cask "viff" do\n'
        '  arch arm: "arm64", intel: "amd64"\n'
        "\n"
        f'  version "{cask_version}"\n'
        f'  sha256 arm:   "{sums["darwin_arm64"]}",\n'
        f'         intel: "{sums["darwin_amd64"]}"\n'
        "\n"
        f'  url "https://github.com/{repo}/releases/download/v#{{version}}/viff-v#{{version}}-darwin-#{{arch}}.dmg"\n'
        '  name "Viff"\n'
        '  desc "Lightweight native Git and Subversion desktop client"\n'
        f'  homepage "https://github.com/{repo}"\n'
        "\n"
        "  depends_on macos: \">= :ventura\"\n"
        "\n"
        '  app "Viff.app"\n'
        "\n"
        "  zap trash: [\n"
        '    "~/Library/Application Support/Viff",\n'
        '    "~/Library/Caches/Viff",\n'
        "  ]\n"
        "end\n"
    )


def render_winget_manifests(tag, digests, repo="1lck/viff"):
    numeric, prerelease = parse_version_tag(tag)
    pkg_version = f"{numeric}-{prerelease}" if prerelease else numeric
    sums = require_release_digests(tag, digests)
    pkg_id = "1lck.Viff"
    url = f"https://github.com/{repo}/releases/download/{tag}/viff-{tag}-windows-amd64-setup.exe"
    sha_upper = sums["windows_setup"].upper()

    version_yaml = (
        "# yaml-language-server: $schema=https://aka.ms/winget-manifest.version.1.6.0.schema.json\n"
        f"PackageIdentifier: {pkg_id}\n"
        f"PackageVersion: {pkg_version}\n"
        "DefaultLocale: en-US\n"
        "ManifestType: version\n"
        "ManifestVersion: 1.6.0\n"
    )
    locale_yaml = (
        "# yaml-language-server: $schema=https://aka.ms/winget-manifest.defaultLocale.1.6.0.schema.json\n"
        f"PackageIdentifier: {pkg_id}\n"
        f"PackageVersion: {pkg_version}\n"
        "PackageLocale: en-US\n"
        "Publisher: Viff contributors\n"
        f"PublisherUrl: https://github.com/{repo}\n"
        f"PackageName: Viff\n"
        f"PackageUrl: https://github.com/{repo}\n"
        "License: MIT\n"
        f"LicenseUrl: https://github.com/{repo}/blob/{tag}/LICENSE\n"
        "ShortDescription: Lightweight native Git and Subversion desktop client\n"
        "Moniker: viff\n"
        "Tags:\n"
        "  - git\n"
        "  - subversion\n"
        "  - svn\n"
        "  - diff\n"
        "  - vcs\n"
        f"ReleaseNotesUrl: https://github.com/{repo}/releases/tag/{tag}\n"
        "ManifestType: defaultLocale\n"
        "ManifestVersion: 1.6.0\n"
    )
    installer_yaml = (
        "# yaml-language-server: $schema=https://aka.ms/winget-manifest.installer.1.6.0.schema.json\n"
        f"PackageIdentifier: {pkg_id}\n"
        f"PackageVersion: {pkg_version}\n"
        "InstallerType: nullsoft\n"
        "Scope: user\n"
        "UpgradeBehavior: install\n"
        "Installers:\n"
        "  - Architecture: x64\n"
        f"    InstallerUrl: {url}\n"
        f"    InstallerSha256: {sha_upper}\n"
        "ManifestType: installer\n"
        "ManifestVersion: 1.6.0\n"
    )
    return {
        f"{pkg_id}.yaml": version_yaml,
        f"{pkg_id}.locale.en-US.yaml": locale_yaml,
        f"{pkg_id}.installer.yaml": installer_yaml,
    }


def write_manifests(tag, sha256sums_path, out_dir, repo="1lck/viff", allow_prerelease=False):
    numeric, prerelease = parse_version_tag(tag)
    if prerelease and not allow_prerelease:
        raise ValueError(f"Refusing to emit stable package manager manifests for prerelease {tag}")
    pkg_version = f"{numeric}-{prerelease}" if prerelease else numeric
    digests = parse_sha256sums(Path(sha256sums_path).read_text(encoding="utf-8"))

    out = Path(out_dir)
    cask_path = out / "homebrew/Casks/viff.rb"
    cask_path.parent.mkdir(parents=True, exist_ok=True)
    cask_path.write_text(render_homebrew_cask(tag, digests, repo=repo), encoding="utf-8")

    winget_dir = out / "winget/manifests/1/1lck/Viff" / pkg_version
    winget_dir.mkdir(parents=True, exist_ok=True)
    written = [cask_path]
    for name, content in render_winget_manifests(tag, digests, repo=repo).items():
        target = winget_dir / name
        target.write_text(content, encoding="utf-8")
        written.append(target)
    return written


def main():
    parser = argparse.ArgumentParser(description=__doc__)
    parser.add_argument("tag", help="release tag, e.g. v0.4.14")
    parser.add_argument("sha256sums", type=Path, help="path to SHA256SUMS")
    parser.add_argument("--repo", default="1lck/viff", help="GitHub owner/repo")
    parser.add_argument("--out", type=Path, required=True, help="output directory (outside dist/)")
    parser.add_argument("--allow-prerelease", action="store_true",
                        help="allow generating manifests for prerelease tags")
    args = parser.parse_args()
    written = write_manifests(
        args.tag,
        args.sha256sums,
        args.out,
        repo=args.repo,
        allow_prerelease=args.allow_prerelease,
    )
    for path in written:
        print(f"Wrote {path}")


if __name__ == "__main__":
    main()
