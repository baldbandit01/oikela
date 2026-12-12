#!/bin/bash
# Disposable lab proof source; execute only as the recorded controller service owner.
# Sends the independently recorded digest and exact verified archive bytes through a trusted pipe.
set -euo pipefail
umask 077
state=$HOME/.local/share/oikela/controller/state
cd "$state"
read -r capture destination snapshot expected < <(python3 - <<'PY'
import json
p=json.load(open('proxmox.json'))
o=p['HomePreparation'];assert o['Status']=='complete' and o['Plan']['CoreOnly'] is True
print(o['CaptureID'],p['HomeBackup']['ID'],o['Receipt']['SnapshotID'],o['Receipt']['SHA256'])
PY
)
[[ "$capture" =~ ^[a-f0-9]{24}$ && "$destination" =~ ^[a-f0-9]{24}$ && "$expected" =~ ^[a-f0-9]{64}$ && "$snapshot" =~ ^[a-zA-Z0-9]+$ ]]
backup_dir="$state/backup-$destination"
export KOPIA_PASSWORD=$(python3 -c 'import json; print(json.load(open("home-backup-credentials.json"))["Password"])')
export XDG_CONFIG_HOME="$backup_dir/configuration" XDG_CACHE_HOME="$backup_dir/cache" KOPIA_LOG_DIR="$backup_dir/logs"
kopia=("$state/tools/kopia-0.23.1" "--config-file=$backup_dir/repository.config" --disable-file-logging --no-progress --no-use-keyring --no-persist-credentials)
object=$("${kopia[@]}" snapshot list "$backup_dir/household-$capture" --show-identical --json | python3 -c 'import json,sys; data=json.load(sys.stdin); assert len(data)==1 and data[0]["id"]==sys.argv[1]; print(data[0]["rootEntry"]["obj"])' "$snapshot")
printf '%s\n' "$expected"
"${kopia[@]}" show "$object/household.tar"
