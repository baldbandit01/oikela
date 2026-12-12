import socket
import subprocess
import tempfile
import unittest
from pathlib import Path

ROOT = Path(__file__).resolve().parents[1]
HELPER = ROOT / 'bootstrap/capture-controller-host-key.pl'
KEY = 'ssh-ed25519 AAAAC3NzaC1lZDI1NTE5AAAAIFixturePublicKeyFixture123456789012345'


class CaptureHostKeyTest(unittest.TestCase):
    def capture(self, transcript):
        with tempfile.TemporaryDirectory(prefix='oikela-serial-', dir='/tmp') as directory:
            path = str(Path(directory) / 'serial.sock')
            try:
                server = socket.socket(socket.AF_UNIX, socket.SOCK_STREAM)
            except PermissionError:
                self.skipTest('local Unix socket creation is blocked by the test sandbox')
            with server:
                server.settimeout(3)
                process = subprocess.Popen(['perl', str(HELPER), path, '3'],
                                           stdout=subprocess.PIPE, stderr=subprocess.PIPE, text=True)
                try:
                    # The reader starts before the VM's serial socket exists.
                    try:
                        server.bind(path)
                    except PermissionError:
                        self.skipTest('local Unix socket binding is blocked by the test sandbox')
                    server.listen(1)
                    with server.accept()[0] as connection:
                        # The reader exits on a duplicate key before consuming the end marker.
                        connection.sendall(''.join(line + '\r\n' for line in transcript).encode())
                    return process.communicate(timeout=5), process.returncode
                finally:
                    if process.poll() is None:
                        process.kill()
                        process.communicate()

    def test_reads_only_key_inside_complete_cloud_init_block(self):
        (out, err), status = self.capture([
            'ssh-ed25519 NOT_A_HOST_KEY operator',
            '-----BEGIN SSH HOST KEY FINGERPRINTS-----',
            '256 SHA256:fixture root@controller (ED25519)',
            '-----END SSH HOST KEY FINGERPRINTS-----',
            '-----BEGIN SSH HOST KEY KEYS-----',
            'ssh-rsa irrelevant root@controller', KEY + ' root@controller',
            '-----END SSH HOST KEY KEYS-----',
        ])
        self.assertEqual(status, 0, err)
        self.assertEqual(out.strip(), KEY)

    def test_rejects_missing_end_marker(self):
        (out, err), status = self.capture(['-----BEGIN SSH HOST KEY KEYS-----', KEY])
        self.assertNotEqual(status, 0)
        self.assertEqual(out, '')
        self.assertIn('before the host key block completed', err)

    def test_rejects_multiple_ed25519_keys(self):
        (out, err), status = self.capture([
            '-----BEGIN SSH HOST KEY KEYS-----', KEY, KEY,
            '-----END SSH HOST KEY KEYS-----',
        ])
        self.assertNotEqual(status, 0)
        self.assertEqual(out, '')
        self.assertIn('multiple ED25519 host keys', err)


if __name__ == '__main__':
    unittest.main()
