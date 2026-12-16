# Runbook opérateur

## Préparation

1. Installez un Debian/Ubuntu 64 bits à jour et Docker Compose v2.
2. Vérifiez l’architecture avec `uname -m` et l’espace avec `df -h`.
3. Clonez le dépôt sur un disque non critique.
4. Lisez [le modèle de sécurité](SECURITY.md).

Le profil pruned par défaut réserve environ 100000 MiB. Ajustez
`BITCOIN_PRUNE_MIB` avant le premier démarrage si nécessaire. Ne réutilisez pas
un disque contenant des données non sauvegardées.

| Stockage disponible | Réglage conseillé | Usage |
| --- | ---: | --- |
| 1 To | `BITCOIN_PRUNE_MIB=100000` | profil NOD-I recommandé |
| 64 Go | `BITCOIN_PRUNE_MIB=10000` | nœud compact dédié |
| 32 Go | `BITCOIN_PRUNE_MIB=2000` à `5000` | très serré, à surveiller |
| eMMC 16 Go | non supporté | la chainstate et le système ne tiennent pas confortablement |

Le [mode pruned documenté par Bitcoin Core](https://bitcoin.org/en/full-node.html#reduce-storage)
télécharge et valide bien toute l’histoire de Bitcoin, puis supprime les
anciens fichiers de blocs au-delà de la cible. Il reste donc un nœud pleinement
validateur, mais pas un nœud d’archive : il ne peut pas servir les anciens blocs
supprimés, `txindex` est désactivé et une reconstruction complète des index peut
nécessiter un nouveau téléchargement.

Pour réutiliser un datadir Bitcoin existant, indiquez son chemin absolu dans
`.env` avant le démarrage :

```bash
BITCOIN_DATA_PATH=/srv/nodi-data/hdd/app-data/btc/.bitcoin
```

Le premier démarrage attribue une seule fois le datadir à l’UID dédié `10001`.
Bitcoin Core peut ensuite rejouer le journal, mettre ses index à niveau et
supprimer les blocs dépassant la cible `BITCOIN_PRUNE_MIB`. Une blockchain est
retéléchargeable ; une éventuelle donnée de wallet ne l’est pas et reste hors
périmètre de ce MVP (`disablewallet=1`).

## Premier démarrage

Le chemin recommandé prépare la configuration, démarre Bitcoin, l’API et le
cockpit, puis construit le mineur sans l’activer :

```bash
./scripts/revive.sh --bitcoin-data /srv/nodi-data/bitcoin
```

Le disque doit déjà être monté. Le script ne lance ni `parted`, ni `mkfs`, ni
formatage implicite. Ajoutez `--miner-address bc1q_votre_adresse` uniquement si
vous souhaitez activer immédiatement le minage opt-in.

Équivalent manuel :

```bash
./scripts/bootstrap.sh
docker compose config --quiet
docker compose up -d --build
docker compose ps
docker compose logs -f --tail=100 bitcoin api control-ui
```

Ouvrez `http://ADRESSE_DU_BOITIER:8080`. La première synchronisation peut durer
plusieurs jours. Un statut `syncing` est normal tant que les blocs progressent,
les pairs sont présents et l’espace disque reste suffisant.

Sur le Compute Module 4, le RPC peut répondre plus lentement pendant la
validation. `BITCOIN_RPC_TIMEOUT_MS=15000` évite les faux états `offline` sans
exposer le RPC ni masquer une erreur persistante. Si le RPC dépasse ce délai,
l’API sert le dernier état connu pendant `BITCOIN_STALE_MS` (5 minutes) avec
`stale: true` ; le cockpit affiche « RPC lent » au lieu de « hors ligne ».
Une erreur qui persiste au-delà de cette fenêtre redevient `offline`.

Les journaux Docker sont plafonnés par service (10 Mo × 3 fichiers) et journald
est limité à 200 Mo par `scripts/init.sh`. Un `docker compose logs` de plusieurs
jours ne peut donc plus remplir l’eMMC.

## Mode cockpit seulement

Ce mode démarre l’API et l’interface sans lancer Bitcoin ni le mineur. Utilisez-
le pour vérifier le store, le SDK, les métriques et l’écran tout en gardant un
ancien NVMe démonté. Le cockpit affiche alors honnêtement Bitcoin `offline` et
le mineur `disabled`.

```bash
./scripts/bootstrap.sh
docker compose config --quiet
docker compose up -d --build --no-deps api
docker compose up -d --build --no-deps control-ui
curl --fail http://127.0.0.1:8080/api/health
```

Ces commandes peuvent créer les volumes Docker déclarés, mais ne montent aucun
disque hôte et ne démarrent pas le service `bitcoin`. Vérifiez avec :

```bash
docker compose ps api control-ui
docker compose ps bitcoin lottery-miner
findmnt
```

Ne montez jamais un disque historique en lecture/écriture pour « essayer » le
MVP. Suivez d’abord la procédure de
[récupération NOD-I v1](HARDWARE_NODI_V1.md#nvme-et-blockchain-existante).

## Diagnostic

```bash
curl --fail http://127.0.0.1:8080/api/health
curl --fail http://127.0.0.1:8080/api/status
docker compose exec bitcoin bitcoin-cli \
  -datadir=/data \
  -rpcuser="$BITCOIN_RPC_USER" \
  -rpcpassword="$BITCOIN_RPC_PASSWORD" \
  getblockchaininfo
```

Ne copiez pas la dernière commande et sa sortie dans une issue si elle révèle
un secret. Le cockpit n’affiche jamais le mot de passe RPC.

### Réglages mesurés sur le boîtier de référence

| Mesure | Valeur constatée | Réglage retenu |
| --- | --- | --- |
| `bitcoind` RSS, nœud archive | 1,44 Go avec `dbcache=450` | ne pas augmenter `BITCOIN_DBCACHE_MIB` sans vérifier `MemAvailable` |
| swap utilisé | 1,9 Go sur un fichier de 4 Go | `vm.swappiness=10`, swap jamais sur l’eMMC |
| lecture API | ~17,8 Mo / 10 s à cause de `miner.log` lu en entier | queue de 128 Ko + cache 3 s |
| journaux Docker (4 j) | 44,5 Mo bitcoin, 31,7 Mo UI | 10 Mo × 3 par service |
| journald | 521,8 Mo | `SystemMaxUse=200M` |
| agent d’écran | 17,6 Mo RSS, ~2,1 % CPU (Python) | agent Go, ~5 Mo, sondage 15 s |

`dbcache` plus grand accélère la validation mais consomme de la RAM ; sur 4 Go
partagés avec le mineur et Docker, 450 Mo est déjà un compromis mesuré. Pour un
nœud réellement à l’étroit, baissez-le plutôt que de pousser le swap.

L’import d’un UTXO set (`loadtxoutset`) n’est pas automatisé : `assumeutxo` n’est
pas exposé clairement par `bitcoind -help-debug` sur cette version. Suivez la
procédure manuelle de Bitcoin Core si vous restaurez un snapshot vérifié.

## Mineur loterie

Avant activation, contrôlez refroidissement, capteur thermique, coût électrique
et adresse de paiement. La probabilité de trouver un bloc est infime.

```bash
./scripts/configure-miner.sh bc1q_votre_adresse
docker compose --profile miner up -d --build lottery-miner
docker compose --profile miner logs -f --tail=100 lottery-miner
```

Arrêt immédiat :

```bash
docker compose --profile miner stop lottery-miner
```

Pour désactiver durablement, remettez `MINER_ENABLED=false` dans `.env`. Le
mineur se met en pause si le capteur atteint `MINER_MAX_TEMP_C` ; si le capteur
n’est pas disponible, surveillez la température du boîtier manuellement.

Quand le profil est démarré et configuré, le commutateur dans Réglages agit
sur le processus de minage dans le conteneur. Le superviseur vérifie le
réglage toutes les 5 à 10 secondes, hors délai des requêtes à l’API, et
applique les pauses de sécurité. `MINER_ENABLED=false` reste prioritaire.

Quand `MINER_PAUSE_DURING_SYNC=true` (défaut), le superviseur interroge
`/api/status` et publie `paused-sync` tant que Bitcoin n’a pas atteint 99,99 %.
C’est volontaire : un thread de minage à 100 % CPU ralentit la validation et
allonge la synchronisation. Le cockpit et l’écran affichent cet état en ambre.

Le superviseur écrit `state.json` de façon atomique, limite `miner.log` à
`MINER_LOG_MAX_BYTES` (5 Mo par défaut) et se déclare non sain si l’état n’a pas
été rafraîchi depuis 3 minutes. L’API ne lit que les 128 derniers Ko du journal.

Sur certains noyaux NOD-I historiques, Docker peut signaler que la limite
mémoire du conteneur n’est pas supportée par les cgroups. Le mineur conserve sa
limite à un thread et son arrêt thermique, mais la limite `256m` n’est alors pas
appliquée par le noyau. Ne masquez pas cet avertissement dans un diagnostic.
Sur le noyau Raspberry Pi `6.1.0-rpi7-rpi-v8` du boîtier de référence,
`cgroup_enable=memory` ajouté à la ligne unique de
`/boot/firmware/cmdline.txt` active le contrôleur après redémarrage.
Vérifiez `memory` dans `/sys/fs/cgroup/cgroup.controllers`, recréez les
conteneurs et contrôlez les plafonds avec `docker stats --no-stream`.

## Réglages protégés

1. Servez le cockpit derrière un reverse proxy HTTPS avec un certificat
   accepté par les navigateurs. Pour un proxy sur le boîtier, ajoutez
   `NODI_HTTP_BIND=127.0.0.1` dans `.env` et pointez le proxy vers
   `http://127.0.0.1:8080`. Exemple Caddy pour un nom local :

   ```caddyfile
   nodi.lan {
       tls internal
       reverse_proxy 127.0.0.1:8080
   }
   ```

   Faites résoudre `nodi.lan` vers le NOD-I et installez l’autorité locale du
   proxy sur les navigateurs qui accèdent à ce nom.
2. Sur le boîtier, lancez la commande suivante depuis le dépôt. Omettez
   `--screen` pour activer le Web seul. L’option `--screen` suppose que
   [l’agent Go](HARDWARE_SCREEN.md#installer-lagent-go-sur-le-boîtier) est déjà
   installé.

   ```bash
   sudo python3 scripts/configure-settings.py https://nodi.lan --screen
   docker compose up -d api control-ui
   ```

3. Ouvrez `https://nodi.lan/settings` et identifiez-vous avec le mot de passe
   choisi. La session expire au bout de 12 h ou lors du redémarrage de l’API.
   Le LCD lit le jeton dédié dans `/etc/nodi/screen-settings.token` et utilise
   `http://127.0.0.1:8788/api/settings`.

Les réglages sont conservés dans le volume `nodi_settings-data`. Utilisez la
procédure ci-dessous avec ce volume et un nom d’archive distinct pour les
sauvegarder. Gardez une copie privée de `.env` et du jeton LCD.

## Avatars de l’écran

Le cockpit (`/avatars`) liste les avatars fournis, installés et ceux du
[catalogue signé](AVATAR_CATALOG.md), et choisit celui que montre le LCD. Les
modifications demandent le mot de passe des réglages
([Réglages protégés](#réglages-protégés)) ; la lecture non.

**Dossier des packs installés.** `/var/lib/nodi/avatars` sur l’hôte
(`NODI_AVATAR_PATH` dans `.env`), monté tel quel dans le conteneur API qui y
écrit ; l’agent d’écran (hôte, utilisateur `nodi-screen`) le lit via
`avatarDir`. `sudo ./scripts/init.sh` le crée. À la main :

```bash
sudo install -d -m 0755 -o 1000 -g 1000 /var/lib/nodi/avatars
docker compose up -d api
```

UID 1000 est l’utilisateur `node` du conteneur ; les packs sont en
`0755`/`0644`, lisibles par `nodi-screen` sans droit d’écriture. Les fichiers
`.catalog-*` du dossier gardent la plus haute séquence de catalogue vue et le
dernier index vérifié (sauvegardez-les avec le dossier si vous tenez à la
protection contre le retour en arrière ; les packs eux-mêmes se réinstallent).
Un `/etc/nodi/screen.json` ancien sans clé `avatarDir` utilise ce dossier par
défaut ; redémarrez l’agent après une mise à jour du binaire.

**Hors ligne.** Rien n’est automatique : sans Internet, le bouton « Vérifier les
mises à jour » affiche « catalogue injoignable » et garde la dernière liste
vérifiée ; les packs déjà installés continuent de servir. Une signature refusée
ou une séquence plus ancienne affiche la raison et ne liste rien du catalogue.

**Autre catalogue (démo, essais).** Dans `.env` (puis `docker compose up -d api`) :

```bash
NODI_AVATAR_CATALOG_URL=https://exemple.test/avatars/        # dossier contenant index.json
```

`http://127.0.0.1:…` n’est accepté qu’avec `NODI_AVATAR_ALLOW_INSECURE_URL=1`.
Un catalogue signé par une autre clé demande `NODI_AVATAR_TRUSTED_KEYS=<chemin
d’un trusted-keys.json>` (même format que
`hardware/screen-agent-go/avatar/standard/trusted-keys.json`) ; en
démonstration locale, lancez `./start_ui.sh` avec ces variables dans
l’environnement. Les publier est l’affaire du dépôt `avatar-packs`
(`tools/publish.py`).

**Dépannage.** Le journal de l’API (`docker compose logs api`) dit pourquoi un
catalogue ou une archive est refusé (identifiant, version, motif). Le journal de
l’agent (`journalctl -u nodi-screen`) dit pourquoi un pack n’est pas affiché ; il
garde alors l’ancien visage et ne le dit qu’une fois.

## Sauvegarde

Le nœud Bitcoin peut resynchroniser sa chaîne ; la donnée irremplaçable du MVP
est l’état du store. Arrêtez l’API pour obtenir une copie cohérente :

```bash
docker compose stop api
docker run --rm \
  --volume nodi_store-data:/source:ro \
  --volume "$PWD/backups:/backup" \
  alpine:3.23.3 \
  tar -czf /backup/nodi-data.tar.gz -C /source .
docker compose start api
```

Conservez aussi `.env` dans un gestionnaire de secrets, jamais dans Git.

## Restauration

La restauration recopie l’état sauvegardé : faites d’abord une sauvegarde, puis
vérifiez manuellement la cible `nodi_store-data` avec `docker volume ls`.

```bash
docker compose down
docker run --rm \
  --volume nodi_store-data:/target \
  --volume "$PWD/backups:/backup:ro" \
  alpine:3.23.3 \
  sh -c 'cd /target && tar -xzf /backup/nodi-data.tar.gz'
docker compose up -d
```

Le MVP ne fournit volontairement aucun script automatique qui efface le volume.

## Mise à jour

Lisez le changelog et sauvegardez avant toute mise à jour.

Sur une petite machine, ne construisez pas les images sur le boîtier : `npm ci`
et la compilation de cpuminer écrivent plusieurs Go sur l’eMMC à chaque passage.
`deploy.sh` construit sur la station de travail puis transfère :

```bash
cp .env.deploy.example .env.deploy
$EDITOR .env.deploy          # DEPLOY_HOST, port SSH, tag
./deploy.sh --dry-run        # affiche le plan
./deploy.sh                  # build arm64 + transfert + redémarrage
./deploy.sh --push           # build multi-arch (arm64 + amd64) vers NODI_REGISTRY
./deploy.sh --no-build       # resynchronise compose/scripts et redémarre
./deploy.sh --with-screen    # installe aussi l’agent d’écran Go
```

Le transfert utilise `docker save | ssh … docker load` quand `NODI_REGISTRY`
est vide, et `docker compose pull` sinon. Dans les deux cas le script élague les
images et le cache de build sur le boîtier, puis vérifie `/api/health`.

Mise à jour sur place (petit changement, ou pas de station disponible) :

```bash
git pull --ff-only
npm ci
npm run check
docker compose build --pull
docker compose up -d
```

Vérifiez ensuite le cockpit, `/api/health`, la progression Bitcoin et l’écran.
