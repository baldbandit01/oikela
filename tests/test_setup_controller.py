import hashlib
import io
import json
import os
from pathlib import Path
import subprocess
import tarfile
import tempfile
import shutil
import unittest

ROOT = Path(__file__).resolve().parents[1]
SCRIPT = ROOT / 'bootstrap/setup-controller.sh'
APPROVAL = 'e' * 64


class SetupControllerTest(unittest.TestCase):
    def setUp(self):
        temporary = tempfile.TemporaryDirectory(prefix='oikela-setup-test-')
        self.addCleanup(temporary.cleanup)
        self.directory = Path(temporary.name)
        self.seed = self.directory / 'seed.qcow2'
        self.seed.write_bytes(b'synthetic seed')
        self.seed_hash = hashlib.sha512(self.seed.read_bytes()).hexdigest()
        self.key = self.directory / 'operator.pub'
        subprocess.run(['ssh-keygen', '-q', '-t', 'ed25519', '-N', '', '-f', str(self.directory / 'operator')], check=True)
        self.snapshot = self.directory / 'snapshot.json'
        self.snapshot.write_text('{}')
        self.log = self.directory / 'calls'
        self.curl_log = self.directory / 'curl-calls'
        self.archive = self.directory / 'release.tar.gz'
        binary = b'''#!/bin/bash
set -eu
printf '%s\\n' "$*" >> "$TEST_CALLS"
if [[ $1 == provider ]]; then
    read -r token
    [[ $token == 'audit@pve!test=fixture' ]]
    echo '{"node":"example-pve","online":true,"cluster_guest_ids":[9902]}'
elif [[ " $* " == *" --approve "* ]]; then
    echo 'mock controller created and stopped'
else
    printf '{\\n  "seed_image_sha512": "%s",\\n  "approval_sha256": "%s"\\n}\\n' "$TEST_SEED_HASH" "$TEST_APPROVAL"
fi
'''
        binary_hash = hashlib.sha256(binary).hexdigest()
        files = {'oikela-linux-amd64': binary,
                 'install-controller.sh': (ROOT / 'bootstrap/install-controller.sh').read_bytes(),
                 'capture-controller-host-key.pl': (ROOT / 'bootstrap/capture-controller-host-key.pl').read_bytes(),
                 'RELEASE': f'version=0.10.0\nbinary_revision={"a" * 40}\nbinary_sha256={binary_hash}\nplatform=linux/amd64\n'.encode()}
        files['SHA256SUMS'] = ''.join(f'{hashlib.sha256(data).hexdigest()}  {name}\n' for name, data in files.items()).encode()
        with tarfile.open(self.archive, 'w:gz') as tar:
            for name, data in files.items():
                info = tarfile.TarInfo(name)
                info.size = len(data)
                info.mode = 0o700 if name == 'oikela-linux-amd64' else 0o600
                tar.addfile(info, io.BytesIO(data))
        self.archive_hash = hashlib.sha256(self.archive.read_bytes()).hexdigest()
        for name, body in {
            'hostname': 'echo example-pve',
            'pvesh': 'exit 99',
            'qm': 'exit 99',
            'qemu-img': 'exit 99',
            'curl': '''printf '%s\\n' "$*" >> "$TEST_CURLS"
while (( $# )); do
  case "$1" in --output) dest=$2; shift;; --url) url=$2; shift;; esac
  shift
done
case "$url" in
  https://mirror.test/release) cp "$TEST_ARCHIVE" "$dest";;
  https://debian.test/seed) cp "$TEST_SEED" "$dest";;
  https://api.github.com/repos/baldbandit01/oikela/releases/latest) printf '%s' "$TEST_LATEST" > "$dest";;
  https://github.com/baldbandit01/oikela/releases/download/v0.10.0/oikela-0.10.0-linux-amd64.tar.gz) cp "$TEST_ARCHIVE" "$dest";;
  https://cdimage.debian.org/images/cloud/trixie/latest/SHA512SUMS) printf '%s  debian-13-genericcloud-amd64.qcow2\\n' "$TEST_SEED_HASH" > "$dest";;
  https://cdimage.debian.org/images/cloud/trixie/) printf '<a href="20261123-2671/">build</a>' > "$dest";;
  https://cdimage.debian.org/images/cloud/trixie/20261123-2671/SHA512SUMS) printf '%s  debian-13-genericcloud-amd64-20261123-2671.qcow2\\n' "$TEST_SEED_HASH" > "$dest";;
  https://cdimage.debian.org/images/cloud/trixie/20261123-2671/*.qcow2) cp "$TEST_SEED" "$dest";;
  *) exit 99;;
esac''',
        }.items():
            path = self.directory / name
            path.write_text('#!/bin/bash\nset -eu\n' + body + '\n')
            path.chmod(0o700)
        self.env = dict(os.environ, PATH=f'{self.directory}:{os.environ["PATH"]}',
                        TMPDIR=str(self.directory), TEST_CALLS=str(self.log), TEST_CURLS=str(self.curl_log),
                        TEST_ARCHIVE=str(self.archive), TEST_SEED=str(self.seed),
                        TEST_SEED_HASH=self.seed_hash, TEST_APPROVAL=APPROVAL,
                        TEST_LATEST=json.dumps(dict(tag_name="v0.10.0", draft=False, prerelease=False)))

    def stub(self, name, body):
        path = self.directory / name
        path.write_text(body)
        path.chmod(0o700)

    def require_jq(self):
        if not shutil.which('jq'):
            self.skipTest('jq is required for online discovery and enrollment tests')

    def test_latest_discovery_and_pasted_key(self):
        self.require_jq()
        answers = ['', self.archive_hash, '', 'staged', '', '9902', 'management', '10.77.20.0/24',
                   '10.77.20.1', '10.77.20.11', '', '', 'owner', 'paste', self.key.read_text().strip(),
                   '', '', '', str(self.snapshot), 'stopped', '']
        result = subprocess.run(['bash', str(SCRIPT)], input='\n'.join(answers) + '\n', env=self.env,
                                text=True, capture_output=True)
        self.assertEqual(result.returncode, 0, result.stderr)
        work = next(self.directory.glob('oikela-controller-setup.*'))
        self.assertIn('20261123-2671/debian-13-genericcloud-amd64-', (work / 'artifacts.txt').read_text())
        self.assertEqual((work / 'operator.pub').read_text(), self.key.read_text())
        self.assertIn('release_version=0.10.0', (work / 'artifacts.txt').read_text())

    def test_latest_rejects_invalid_channels_before_archive_download(self):
        self.require_jq()
        for changes in [dict(draft=True), dict(prerelease=True), dict(tag_name='v01.2.3'),
                        dict(tag_name='v1.0.0-rc.1'), dict(tag_name='../escape')]:
            metadata = json.loads(self.env['TEST_LATEST'])
            metadata.update(changes)
            result = subprocess.run(['bash', str(SCRIPT)], input='latest\n',
                                    env=dict(self.env, TEST_LATEST=json.dumps(metadata)),
                                    text=True, capture_output=True)
            self.assertIn('Latest is unavailable', result.stderr)
            self.assertNotIn('/download/', self.curl_log.read_text())

    def pinned_launcher(self, archive_hash):
        launcher = self.directory / 'pinned-setup-controller.sh'
        launcher.write_text(SCRIPT.read_text()
                            .replace('bundled_release_version=\n', 'bundled_release_version=0.10.0\n')
                            .replace('bundled_archive_sha256=\n', f'bundled_archive_sha256={archive_hash}\n'))
        return launcher

    def test_pinned_launcher_starts_with_site_setup(self):
        launcher = self.pinned_launcher(self.archive_hash)
        answers = ['staged', '', '9902', 'management', '10.77.20.0/24', '10.77.20.1',
                   '10.77.20.11', '', '', 'owner', str(self.key), '', '', '',
                   str(self.snapshot), 'stopped', '']
        result = subprocess.run(['bash', str(launcher)], input='\n'.join(answers) + '\n',
                                env=self.env, text=True, capture_output=True)
        self.assertEqual(result.returncode, 0, result.stderr)
        self.assertIn('Preview saved', result.stdout)
        self.assertNotIn('/releases/latest', self.curl_log.read_text())
        self.assertNotIn('--approve', self.log.read_text())

    def test_pinned_launcher_rejects_wrong_archive_before_setup(self):
        result = subprocess.run(['bash', str(self.pinned_launcher('0' * 64))], input='',
                                env=self.env, text=True, capture_output=True)
        self.assertNotEqual(result.returncode, 0)
        self.assertIn('checksum mismatch', result.stderr)
        self.assertFalse(self.log.exists())

    def test_enrollment_approval_rejected_before_create(self):
        self.require_jq()
        result = self.run_setup(live=True, approval='c' * 64, flow='enroll')
        self.assertNotEqual(result.returncode, 0)
        self.assertIn('enrollment approval mismatch', result.stderr)
        self.assertNotIn('--approve', self.log.read_text())
        self.assertFalse(list(self.directory.glob('oikela-enrollment.*')))

    def test_full_enrollment_with_mocked_proxmox_and_ssh(self):
        self.enrollment_case('none')

    def test_cloud_init_hostname_in_user_data(self):
        self.enrollment_case('user-hostname')

    def test_cloud_init_wrong_hostname_prevents_boot(self):
        self.enrollment_case('wrong-hostname')

    def test_cloud_init_mismatch_prevents_boot(self):
        self.enrollment_case('bad-config')

    def test_interrupted_enrollment_keeps_recovery_evidence(self):
        self.enrollment_case('interrupt')

    def test_missing_host_key_stops_before_ssh(self):
        self.enrollment_case('host-key-missing')

    def test_transient_ssh_timeout_during_cloud_init_is_retried(self):
        self.enrollment_case('ssh-timeout')

    def test_cloud_init_recoverable_status_still_checks_guest(self):
        self.enrollment_case('cloud-init-recoverable')

    def test_fatal_cloud_init_failure_stops_before_install(self):
        self.enrollment_case('cloud-init-fatal')

    def test_ssh_host_key_failure_is_not_retried(self):
        self.enrollment_case('ssh-host-key-failure')

    def test_audit_denial_still_removes_temporary_enrollment_key(self):
        self.enrollment_case('audit-denied')

    def enrollment_case(self, fault):
        self.require_jq()
        self.stub('qm', r"""#!/bin/bash
set -eu
printf 'qm %s\n' "$*" >> "$TEST_CALLS"
case "$1" in
set) cp "$4" "$TMPDIR/mock-keys"
     if [[ ${TEST_FAULT:-} == interrupt ]]; then kill -TERM "$PPID"; fi ;;
status) echo 'status: stopped' ;;
config) if [[ ${TEST_FAULT:-} == bad-config ]]; then echo 'name: wrong-controller'; exit 0; fi; cat <<'CONFIG'
name: oikela-controller
cores: 2
memory: 2048
onboot: 0
boot: order=scsi0
citype: nocloud
serial0: socket
ciuser: owner
ipconfig0: ip=10.77.20.11/24,gw=10.77.20.1
net0: virtio=AA:BB:CC:DD:EE:FF,bridge=management,firewall=1
scsi0: local-zfs:vm-9902-disk-0,size=16G
CONFIG
;;
cloudinit) [[ $2 != update ]] || exit 0
    case "$4" in
    user) echo "user: owner"
        if [[ ${TEST_FAULT:-} == user-hostname || ${TEST_FAULT:-} == wrong-hostname ]]; then
            if [[ ${TEST_FAULT:-} == wrong-hostname ]]; then
                echo 'hostname: wrong-controller'
            else
                echo 'hostname: oikela-controller'
            fi
        fi
        cat "$TMPDIR/mock-keys";;
    network) echo '10.77.20.11 10.77.20.1';;
    meta) if [[ ${TEST_FAULT:-} == user-hostname ]]; then
            echo 'instance-id: fixture'
          else
            echo 'hostname: oikela-controller'
          fi;;
    esac ;;
start) : ;;
*) exit 90 ;;
esac
""")
        self.stub('perl', r"""#!/bin/bash
set -eu
[[ $* == *'capture-controller-host-key.pl /var/run/qemu-server/9902.serial0 300' ]]
[[ ${TEST_FAULT:-} != host-key-missing ]] || exit 1
cut -d' ' -f1,2 "$TMPDIR/host.pub"
""")
        subprocess.run(['ssh-keygen', '-q', '-t', 'ed25519', '-N', '', '-f', str(self.directory / 'host')], check=True)
        self.stub('sleep', 'exit 0')
        self.stub('ssh', r"""#!/bin/bash
set -eu
while [[ $1 == -* ]]; do shift 2; done
shift
printf 'ssh %s\n' "$*" >> "$TEST_CALLS"
case "$*" in
true|'sudo -n true'|*authorized_keys*) : ;;
'cloud-init status --wait --format json')
    if [[ ${TEST_FAULT:-} == ssh-host-key-failure ]]; then
        echo 'Host key verification failed.' >&2
        exit 255
    fi
    if [[ ${TEST_FAULT:-} == ssh-timeout && ! -f $TMPDIR/first-ssh-timeout ]]; then
        touch "$TMPDIR/first-ssh-timeout"
        echo 'ssh: connect to host 10.77.20.11 port 22: Connection timed out' >&2
        exit 255
    fi
    if [[ ${TEST_FAULT:-} == cloud-init-recoverable ]]; then
        echo '{"status":"done","errors":[],"recoverable_errors":{"WARNING":["fixture warning"]}}'
        exit 2
    fi
    if [[ ${TEST_FAULT:-} == cloud-init-fatal ]]; then
        echo '{"status":"error","errors":["fixture fatal error"],"recoverable_errors":{}}'
        exit 1
    fi
    echo '{"status":"done","errors":[],"recoverable_errors":{}}';;
'hostname -s') echo 'oikela-controller';;
'ip -4 -o address show') echo '2: eth0 inet 10.77.20.11/24 scope global';;
'ip -4 route show default') echo 'default via 10.77.20.1 dev eth0';;
'sudo -n install'*) cat > "$TMPDIR/mock-installed";;
'sha256sum /usr/local/bin/oikela') sha256sum "$TMPDIR/mock-installed";;
*'claims.json'*) if [[ $* == *'provider inspect'* ]]; then read -r token; [[ $token == 'audit@pve!test=fixture' ]]; [[ ${TEST_FAULT:-} != audit-denied ]] || exit 1; echo '{"node":"example-pve","online":true,"cluster_guest_ids":[9902]}'; else cat >/dev/null; fi;;
*) exit 91;;
esac
""")
        answers = [str(self.archive), self.archive_hash, str(self.seed), self.seed_hash, 'live', '', '9902',
                   'management', '10.77.20.0/24', '10.77.20.1', '10.77.20.11', '', '', 'owner',
                   str(self.key), '', '', '', '', '', '', 'https://pve.test:8006', '',
                   'audit@pve!test=fixture', 'enroll']
        proc = subprocess.Popen(['bash', str(SCRIPT)], env=dict(self.env, TEST_FAULT=fault), text=True, stdin=subprocess.PIPE,
                                stdout=subprocess.PIPE, stderr=subprocess.PIPE)
        try:
            proc.stdin.write('\n'.join(answers) + '\n')
            proc.stdin.flush()
            for line in proc.stdout:
                if line.startswith('Enrollment approval SHA-256: '):
                    approval = line.split()[-1]
                    break
            else:
                self.fail(proc.stderr.read())
            proc.stdin.write(approval + '\nyes\n')
            proc.stdin.flush()
            out, err = proc.communicate(timeout=15)
            if fault == 'host-key-missing':
                self.assertNotEqual(proc.returncode, 0)
                self.assertIn('Could not verify the new controller host key', err)
                self.assertIn('qm start 9902', self.log.read_text())
                self.assertNotIn('ssh ', self.log.read_text())
                self.assertFalse(list(self.directory.glob('oikela-enrollment.*')))
                return
            if fault == 'cloud-init-fatal':
                self.assertNotEqual(proc.returncode, 0)
                self.assertIn('fixture fatal error', err)
                self.assertNotIn('sudo -n install', self.log.read_text())
                return
            if fault == 'ssh-host-key-failure':
                self.assertNotEqual(proc.returncode, 0)
                self.assertIn('Host key verification failed', err)
                self.assertEqual(self.log.read_text().count('ssh cloud-init status --wait'), 1)
                self.assertNotIn('sudo -n install', self.log.read_text())
                return
            if fault == 'audit-denied':
                self.assertNotEqual(proc.returncode, 0)
                self.assertIn('API verification failed after temporary key removal', err)
                work = next(self.directory.glob('oikela-controller-setup.*'))
                receipt = json.loads((work / 'enrollment-result.json').read_text())
                self.assertEqual((receipt['outcome'], receipt['stage']), ('interrupted', 'inspect-result'))
                self.assertEqual((self.directory / 'mock-keys').read_text(), self.key.read_text())
                self.assertFalse(list(self.directory.glob('oikela-enrollment.*')))
                return
            if fault not in ('none', 'user-hostname', 'ssh-timeout', 'cloud-init-recoverable'):
                self.assertNotEqual(proc.returncode, 0)
                if fault == 'interrupt':
                    self.assertEqual(proc.returncode, 143)
                    self.assertIn('Installation stopped at cloud-init', err)
                    work = next(self.directory.glob('oikela-controller-setup.*'))
                    self.assertTrue((work / 'enrollment.pub').is_file())
                    self.assertTrue((work / 'enrollment.sha256').is_file())
                    receipt = json.loads((work / 'enrollment-result.json').read_text())
                    self.assertEqual((receipt['outcome'], receipt['stage']), ('interrupted', 'cloud-init'))
                elif fault == 'wrong-hostname':
                    self.assertIn('Cloud-Init hostname mismatch in user data', err)
                else:
                    self.assertIn('configuration mismatch', err)
                self.assertNotIn('qm start', self.log.read_text())
                self.assertFalse(list(self.directory.glob('oikela-enrollment.*')))
                return
            self.assertEqual(proc.returncode, 0, err)
            self.assertIn('Installed oikela-controller', out)
            work = next(self.directory.glob('oikela-controller-setup.*'))
            receipt = json.loads((work / 'enrollment-result.json').read_text())
            self.assertEqual((receipt['outcome'], receipt['stage']), ('verified', 'complete'))
            expected_host = ' '.join((self.directory / 'host.pub').read_text().split()[:2])
            self.assertEqual((work / 'host-public-key.txt').read_text().strip(), expected_host)
            calls = self.log.read_text()
            self.assertIn('qm start 9902', calls)
            if fault == 'ssh-timeout':
                self.assertEqual(calls.count('ssh cloud-init status --wait'), 2)
            if fault == 'cloud-init-recoverable':
                self.assertIn('fixture warning', err)
                self.assertIn('ssh sudo -n true', calls)
            self.assertIn('provider inspect --url https://pve.test:8006', calls)
            self.assertNotIn('audit@pve!test=fixture', calls + out + err)
            self.assertFalse(list(self.directory.glob('oikela-enrollment.*')))
            self.assertEqual((self.directory / 'mock-keys').read_text(), self.key.read_text())
        finally:
            if proc.poll() is None:
                proc.kill()
                proc.communicate()

    def run_setup(self, *, live=False, remote=False, approval='', archive_hash=None, flow='stopped', key_path=None, origin='https://pve.test:8006', numbered=False, reserved='192.168.50.0/24', controller_ip='10.77.20.11', placement=('9902', 'management', '10.77.20.0/24', '10.77.20.1')):
        package = ['https://mirror.test/release', archive_hash or self.archive_hash] if remote else [str(self.archive), archive_hash or self.archive_hash]
        seed = 'https://debian.test/seed' if remote else str(self.seed)
        key_answers = ['1', str(key_path or self.key)] if numbered else [str(key_path or self.key)]
        mode = ('1' if live else '2') if numbered else ('live' if live else 'staged')
        answers = package + [seed, self.seed_hash, mode, '', *placement, controller_ip, '', '', 'owner', *key_answers, '', '',
                             reserved]
        answers += ['192.168.50.10', '', '', origin, '', 'audit@pve!test=fixture'] if live else [str(self.snapshot)]
        return subprocess.run(['bash', str(SCRIPT)], input='\n'.join(answers + [('1' if flow == 'enroll' else '2') if numbered else flow, approval]) + '\n',
                              env=self.env, text=True, capture_output=True, check=False)

    def test_missing_jq_requires_package_approval(self):
        self.require_jq()
        self.stub('id', 'echo 0')
        self.stub('apt-get', r"""printf '%s\n' "$*" >> "$TMPDIR/apt-calls"
if [[ $1 == --assume-yes ]]; then touch "$TMPDIR/jq-installed"; fi""")
        env = dict(self.env)
        env['BASH_FUNC_command%%'] = """() {
    if [[ $* == '-v jq' && ! -e $TMPDIR/jq-installed ]]; then return 1; fi
    builtin command "$@"
}"""
        answers = [str(self.archive), self.archive_hash, str(self.seed), self.seed_hash, 'live']
        for approval in ('', 'yes'):
            with self.subTest(approval=approval):
                log = self.directory / 'apt-calls'
                log.unlink(missing_ok=True)
                result = subprocess.run(
                    ['bash', str(SCRIPT)], input='\n'.join(answers + [approval]) + '\n',
                    env=env, text=True, capture_output=True,
                )
                calls = log.read_text().splitlines()
                self.assertEqual(calls[0], '--simulate --no-install-recommends --no-upgrade --no-remove install jq')
                self.assertIn('Read Proxmox network and enrollment data', result.stderr)
                if approval:
                    self.assertEqual(calls[1:], ['--assume-yes --no-install-recommends --no-upgrade --no-remove install jq'])
                    self.assertIn('input ended', result.stderr)
                else:
                    self.assertEqual(len(calls), 1)
                    self.assertIn('Prerequisite installation declined', result.stderr)
                self.assertFalse(self.log.exists())

    def stub_discovery(self, networks, subnets=None, other_subnets=None):
        (self.directory / 'networks.json').write_text(json.dumps(networks))
        if subnets is not None:
            (self.directory / 'vnets.json').write_text(json.dumps(subnets))
        if other_subnets is not None:
            (self.directory / 'other-subnets.json').write_text(json.dumps(other_subnets))
        self.stub('pvesh', r"""#!/bin/bash
set -eu
printf '%s\n' "$*" >> "$TMPDIR/pvesh-calls"
case "$*" in
'get /cluster/nextid --output-format json') echo '"9903"';;
'get /nodes/example-pve/network --output-format json') cat "$TMPDIR/networks.json";;
'get /cluster/sdn/vnets --running 1 --output-format json')
    if [[ -f $TMPDIR/other-subnets.json ]]; then
        echo '[{"vnet":"srdev"},{"vnet":"srprod"}]'
    elif [[ -f $TMPDIR/vnets.json ]]; then echo '[{"vnet":"srdev"}]'; else echo '[]'; fi;;
'get /cluster/sdn/vnets/srprod/subnets --running 1 --output-format json') cat "$TMPDIR/other-subnets.json";;
'get /cluster/sdn/vnets/'*'/subnets --running 1 --output-format json') cat "$TMPDIR/vnets.json";;
*) exit 99;;
esac
""")

    def test_live_precheck_suggests_id_bridge_and_masked_subnet(self):
        self.require_jq()
        self.stub_discovery([
            {'type': 'bridge', 'active': 1, 'iface': 'vmbr0', 'cidr': '192.0.2.5/24', 'gateway': '192.0.2.1'},
            {'type': 'bridge', 'active': True, 'iface': 'guest', 'cidr': '10.77.20.14/27'},
            {'type': 'bridge', 'active': 0, 'iface': 'inactive'},
        ])
        result = self.run_setup(live=True, placement=('', '', '', '10.77.20.1'))
        self.assertEqual(result.returncode, 0, result.stderr)
        work = next(self.directory.glob('oikela-controller-setup.*'))
        inventory = json.loads((work / 'controller.json').read_text())
        self.assertEqual(inventory['guests']['controller']['id'], 9903)
        self.assertEqual(inventory['existing_guest_network'], 'guest')
        self.assertEqual(inventory['guest_network'], '10.77.20.0/27')
        self.assertNotIn('inactive', result.stderr)
        self.assertEqual((self.directory / 'pvesh-calls').read_text().splitlines(), [
            'get /cluster/nextid --output-format json', 'get /nodes/example-pve/network --output-format json',
            'get /cluster/sdn/vnets --running 1 --output-format json',
            'get /cluster/sdn/vnets/guest/subnets --running 1 --output-format json'])

    def test_selected_sdn_vnet_supplies_network_defaults(self):
        self.require_jq()
        self.stub_discovery([], [
            {'cidr': '10.77.20.0/24', 'gateway': '10.77.20.1'},
            {'cidr': 'fd00::/64', 'gateway': 'fd00::1'},
        ])
        result = self.run_setup(live=True, placement=('9912', 'srdev', '', ''))
        self.assertEqual(result.returncode, 0, result.stderr)
        work = next(self.directory.glob('oikela-controller-setup.*'))
        inventory = json.loads((work / 'controller.json').read_text())
        self.assertEqual(inventory['guest_network'], '10.77.20.0/24')
        self.assertEqual(inventory['guest_gateway'], '10.77.20.1')
        self.assertIn('Running SDN VNets: srdev', result.stderr)
        self.assertIn('Running SDN configuration for srdev', result.stderr)

    def test_numbered_choices_and_proxmox_url_with_trailing_slash(self):
        self.require_jq()
        self.stub_discovery([], [{'cidr': '10.77.20.0/24', 'gateway': '10.77.20.1'}])
        result = self.run_setup(live=True, numbered=True, placement=('9912', '1', '', ''),
                                origin='https://pve.test:8006/')
        self.assertEqual(result.returncode, 0, result.stderr)
        self.assertIn('1) Use a public key file', result.stderr)
        self.assertIn('2) stopped', result.stderr)
        work = next(self.directory.glob('oikela-controller-setup.*'))
        inventory = json.loads((work / 'controller.json').read_text())
        self.assertEqual(inventory['existing_guest_network'], 'srdev')
        self.assertIn('--url https://pve.test:8006 --node', self.log.read_text())

    def test_proxmox_url_with_non_root_path_stops_before_api_access(self):
        self.require_jq()
        result = self.run_setup(live=True, origin='https://pve.test:8006/api2/json')
        self.assertNotEqual(result.returncode, 0)
        self.assertIn('Enter an HTTPS URL with a host and optional port', result.stderr)
        self.assertFalse(self.log.exists())

    def test_reserved_networks_are_discovered_and_normalized(self):
        self.require_jq()
        self.stub_discovery(
            [{'type': 'bridge', 'active': 1, 'iface': 'vmbr2', 'cidr': '10.77.20.1/24'}],
            [{'cidr': '10.77.30.0/24', 'gateway': '10.77.30.1'}],
            [{'cidr': '10.77.10.0/24', 'gateway': '10.77.10.1'}],
        )
        result = self.run_setup(live=True, placement=('9912', 'srdev', '', ''),
                                controller_ip='10.77.30.20',
                                reserved='10.77.20.1/24,10.77.10.1/24, 192.168.1.7/24')
        self.assertEqual(result.returncode, 0, result.stderr)
        work = next(self.directory.glob('oikela-controller-setup.*'))
        inventory = json.loads((work / 'controller.json').read_text())
        self.assertEqual(inventory['reserved_networks'],
                         ['10.77.20.0/24', '10.77.10.0/24', '192.168.1.0/24'])
        self.assertIn('Other IPv4 networks detected and reserved automatically:', result.stderr)
        claims = json.loads((work / 'claims.json').read_text())
        self.assertEqual(claims['allocated_ipv4_networks'],
                         ['10.77.30.0/24', *inventory['reserved_networks']])

    def test_reserved_networks_reject_selected_subnet(self):
        result = self.run_setup(reserved='10.77.20.1/24')
        self.assertNotEqual(result.returncode, 0)
        self.assertIn('selected controller network is already accounted for', result.stderr)
        self.assertFalse(self.log.exists())

    def test_multiple_sdn_subnets_require_an_explicit_choice(self):
        self.require_jq()
        self.stub_discovery([], [
            {'cidr': '10.77.20.0/24', 'gateway': '10.77.20.1'},
            {'cidr': '10.77.21.0/24', 'gateway': '10.77.21.1'},
        ])
        result = self.run_setup(live=True, placement=('9912', 'srdev', '', ''))
        self.assertNotEqual(result.returncode, 0)
        self.assertIn('Multiple IPv4 subnets', result.stderr)
        self.assertIn('Controller subnet (CIDR) is required', result.stderr)
        self.assertFalse(self.log.exists())

    def test_overrides_keep_operator_choices_and_staged_mode_skips_discovery(self):
        self.require_jq()
        self.stub_discovery([{'type': 'bridge', 'active': 1, 'iface': 'guest', 'cidr': '10.77.20.14/27'}])
        live = self.run_setup(live=True)
        self.assertEqual(live.returncode, 0, live.stderr)
        staged = self.run_setup()
        self.assertEqual(staged.returncode, 0, staged.stderr)
        self.assertEqual(len((self.directory / 'pvesh-calls').read_text().splitlines()), 4)
        for work in self.directory.glob('oikela-controller-setup.*'):
            inventory = json.loads((work / 'controller.json').read_text())
            self.assertEqual(inventory['guests']['controller']['id'], 9902)
            self.assertEqual(inventory['existing_guest_network'], 'management')
            self.assertEqual(inventory['guest_network'], '10.77.20.0/24')

    def test_ambiguous_bridges_do_not_get_a_default(self):
        self.require_jq()
        self.stub_discovery([{'type': 'bridge', 'active': 1, 'iface': name} for name in ('guest-a', 'guest-b')])
        result = self.run_setup(live=True, placement=('', '', '10.77.20.0/24', '10.77.20.1'))
        self.assertNotEqual(result.returncode, 0)
        self.assertIn('guest-a', result.stderr)
        self.assertIn('guest-b', result.stderr)
        self.assertIn('invalid identifier', result.stderr)
        self.assertFalse(self.log.exists())

    def test_staged_preview_builds_only_controller_without_network(self):
        result = self.run_setup()
        self.assertEqual(result.returncode, 0, result.stderr)
        work = next(self.directory.glob('oikela-controller-setup.*'))
        inventory = json.loads((work / 'controller.json').read_text())
        self.assertEqual(set(inventory['guests']), {'controller'})
        self.assertEqual(inventory['guests']['controller']['id'], 9902)
        self.assertFalse(self.curl_log.exists())
        self.assertNotIn('--approve', self.log.read_text())
        self.assertNotIn('provider inspect', self.log.read_text())

    def test_remote_live_approval_calls_mock_once(self):
        result = self.run_setup(live=True, remote=True, approval=APPROVAL)
        self.assertEqual(result.returncode, 0, result.stderr)
        calls = self.log.read_text().splitlines()
        self.assertEqual(sum('--approve' in line for line in calls), 1)
        self.assertTrue(calls[0].startswith('provider inspect'))
        self.assertEqual(len(self.curl_log.read_text().splitlines()), 2)
        work = next(self.directory.glob('oikela-controller-setup.*'))
        self.assertEqual(json.loads((work / 'claims.json').read_text())['allocated_ipv4'], ['192.168.50.10', '10.77.20.1'])
        self.assertNotIn('audit@pve!test=fixture', result.stdout + result.stderr + self.log.read_text())

    def test_bad_package_never_runs_binary(self):
        result = self.run_setup(archive_hash='0' * 64)
        self.assertNotEqual(result.returncode, 0)
        self.assertIn('checksum mismatch', result.stderr)
        self.assertFalse(self.log.exists())

    def test_stale_approval_stops_after_preview(self):
        result = self.run_setup(approval='c' * 64)
        self.assertNotEqual(result.returncode, 0)
        self.assertNotIn('--approve', self.log.read_text())

    def test_private_key_is_not_staged(self):
        result = self.run_setup(key_path=self.directory / 'operator')
        self.assertNotEqual(result.returncode, 0)
        self.assertIn('supply one bare OpenSSH public key', result.stderr)
        work = next(self.directory.glob('oikela-controller-setup.*'))
        self.assertFalse((work / 'operator.pub').exists())
