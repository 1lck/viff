from pathlib import Path
import tempfile
import unittest
import unittest.mock

import package
import package_manifests


SAMPLE_SUMS = """\
1111111111111111111111111111111111111111111111111111111111111111  ./viff-v0.4.14-darwin-arm64.dmg
2222222222222222222222222222222222222222222222222222222222222222  *./viff-v0.4.14-darwin-amd64.dmg
3333333333333333333333333333333333333333333333333333333333333333  viff-v0.4.14-windows-amd64-setup.exe
4444444444444444444444444444444444444444444444444444444444444444  *viff-v0.4.14-windows-amd64.zip
5555555555555555555555555555555555555555555555555555555555555555  ./viff-v0.4.14-linux-amd64.deb
6666666666666666666666666666666666666666666666666666666666666666  ./viff-v0.4.14-linux-amd64.tar.gz
"""


class PackageManifestsTest(unittest.TestCase):
    def test_parse_sha256sums_and_render_cask(self):
        digests = package_manifests.parse_sha256sums(SAMPLE_SUMS)
        cask = package_manifests.render_homebrew_cask("v0.4.14", digests)
        self.assertIn('version "0.4.14"', cask)
        self.assertIn('arm:   "' + "1" * 64 + '"', cask)
        self.assertIn('intel: "' + "2" * 64 + '"', cask)
        self.assertIn('depends_on macos: ">= :ventura"', cask)
        self.assertIn('app "Viff.app"', cask)

    def test_render_winget_manifests(self):
        digests = package_manifests.parse_sha256sums(SAMPLE_SUMS)
        files = package_manifests.render_winget_manifests("v0.4.14", digests)
        self.assertEqual(
            set(files),
            {"1lck.Viff.yaml", "1lck.Viff.locale.en-US.yaml", "1lck.Viff.installer.yaml"},
        )
        installer = files["1lck.Viff.installer.yaml"]
        self.assertIn("InstallerType: nullsoft", installer)
        self.assertIn("Scope: user", installer)
        self.assertIn("InstallerSha256: " + "3" * 64, installer)
        self.assertIn(
            "https://github.com/1lck/viff/releases/download/v0.4.14/viff-v0.4.14-windows-amd64-setup.exe",
            installer,
        )

    def test_write_manifests_rejects_prerelease_by_default(self):
        rc_sums = SAMPLE_SUMS.replace("v0.4.14", "v0.5.0-rc.1")
        with tempfile.TemporaryDirectory() as tmp:
            sums_file = Path(tmp) / "SHA256SUMS"
            sums_file.write_text(rc_sums, encoding="utf-8")
            with self.assertRaises(ValueError):
                package_manifests.write_manifests("v0.5.0-rc.1", sums_file, Path(tmp) / "out")
            written = package_manifests.write_manifests(
                "v0.5.0-rc.1", sums_file, Path(tmp) / "out", allow_prerelease=True
            )
            self.assertEqual(len(written), 4)
            for p in written:
                self.assertTrue(p.is_file())

    def test_missing_required_asset_raises(self):
        incomplete = "\n".join(SAMPLE_SUMS.splitlines()[:2])
        digests = package_manifests.parse_sha256sums(incomplete)
        with self.assertRaises(ValueError):
            package_manifests.render_winget_manifests("v0.4.14", digests)


class PackageSigningHelpersTest(unittest.TestCase):
    def test_mac_codesign_args_default_adhoc(self):
        self.assertEqual(
            package.mac_codesign_args("/tmp/Viff.app", identity=""),
            ["codesign", "--force", "--sign", "-", "/tmp/Viff.app"],
        )

    def test_mac_codesign_args_developer_id(self):
        self.assertEqual(
            package.mac_codesign_args(
                "/tmp/Viff.app",
                identity="Developer ID Application: Example (TEAM123)",
                hardened_runtime=True,
            ),
            [
                "codesign",
                "--force",
                "--timestamp",
                "--options",
                "runtime",
                "--sign",
                "Developer ID Application: Example (TEAM123)",
                "/tmp/Viff.app",
            ],
        )
        self.assertEqual(
            package.mac_codesign_args(
                "/tmp/viff.dmg",
                identity="Developer ID Application: Example (TEAM123)",
                hardened_runtime=False,
            ),
            [
                "codesign",
                "--force",
                "--timestamp",
                "--sign",
                "Developer ID Application: Example (TEAM123)",
                "/tmp/viff.dmg",
            ],
        )

    def test_mac_notary_submit_args(self):
        self.assertIsNone(package.mac_notary_submit_args("/tmp/viff.dmg", env={}))
        self.assertEqual(
            package.mac_notary_submit_args(
                "/tmp/viff.dmg",
                env={
                    "APPLE_NOTARY_KEY_PATH": "/tmp/AuthKey.p8",
                    "APPLE_NOTARY_KEY_ID": "KEY123",
                    "APPLE_NOTARY_ISSUER_ID": "ISSUER456",
                },
            ),
            [
                "xcrun",
                "notarytool",
                "submit",
                "/tmp/viff.dmg",
                "--key",
                "/tmp/AuthKey.p8",
                "--key-id",
                "KEY123",
                "--issuer",
                "ISSUER456",
                "--wait",
            ],
        )

    def test_windows_signtool_args(self):
        self.assertIsNone(package.windows_signtool_args("C:/viff.exe", env={}))
        self.assertEqual(
            package.windows_signtool_args(
                "C:/viff.exe",
                signtool="signtool.exe",
                env={
                    "WINDOWS_SIGN_PFX": "C:/cert.pfx",
                    "WINDOWS_SIGN_PFX_PASSWORD": "secret",
                    "WINDOWS_TIMESTAMP_URL": "http://timestamp.digicert.com",
                },
            ),
            [
                "signtool.exe",
                "sign",
                "/fd",
                "SHA256",
                "/f",
                "C:/cert.pfx",
                "/p",
                "secret",
                "/tr",
                "http://timestamp.digicert.com",
                "/td",
                "SHA256",
                "C:/viff.exe",
            ],
        )


    def test_sign_windows_binary_redacts_password_on_error(self):
        with unittest.mock.patch.dict(
            "os.environ",
            {"WINDOWS_SIGN_PFX": "C:/cert.pfx", "WINDOWS_SIGN_PFX_PASSWORD": "TopSecretPassword123"},
            clear=False,
        ), unittest.mock.patch("package.shutil.which", return_value="signtool.exe"), unittest.mock.patch(
            "package.run",
            side_effect=package.subprocess.CalledProcessError(1, ["signtool.exe", "/p", "TopSecretPassword123"]),
        ):
            with self.assertRaises(RuntimeError) as ctx:
                package.sign_windows_binary("C:/viff.exe")
            self.assertNotIn("TopSecretPassword123", str(ctx.exception))


if __name__ == "__main__":
    unittest.main()
