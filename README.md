# NOD-I Revival

NOD-I Revival remet les boîtiers NOD-I en service avec un socle communautaire,
auditable et sans dépendance à l’infrastructure historique.

Le MVP fournit déjà quatre surfaces cohérentes :

- un nœud Bitcoin Core 32.1, pruned et sans wallet embarqué ;
- un mineur loterie SHA-256d, construit depuis les sources et désactivé par défaut ;
- un store open source avec manifeste SDK, propositions et vote communautaire ;
- un cockpit web et un agent pour écran ST7789 320×240, dont l’avatar se choisit,
  s’installe et se met à jour depuis un [catalogue signé](docs/AVATAR_CATALOG.md)
  (écran *Avatars* du cockpit).

> [!WARNING]
> Pré-alpha. N’utilisez pas ce projet pour conserver des fonds. Le wallet, les
> seeds, le formatage automatique de disque et l’exécution distante de Compose
> communautaires sont volontairement hors périmètre.

## Voir le MVP en 2 minutes

Sur macOS ou Linux, lancez le cockpit de démonstration et le LCD virtuel depuis
la racine du dépôt. Prérequis : Node.js 22.12+, npm et Go 1.25+.

```bash
./start_ui.sh
```

Ouvrez le cockpit sur `http://127.0.0.1:5173/` et le LCD sur
`http://127.0.0.1:5173/screen`. Glissez et cliquez sur le LCD pour simuler le
tactile. Le mot de passe des réglages de démo est `nodi-demo`. Les états
de Bitcoin, du mineur et du boîtier sont simulés. Les votes et réglages de
démo sont conservés dans `data/demo/`. Utilisez `Ctrl+C` pour arrêter les
trois processus.

Le scénario par défaut est `ready`. Deux variantes permettent de tester la
synchronisation et la surchauffe. Activez le mineur dans Réglages pour voir
son état simulé passer en pause :

```bash
./start_ui.sh --scenario sync
./start_ui.sh --scenario thermal --port 5180
```

Le premier lancement peut télécharger les dépendances npm et Go.

## Lancer la stack sur un boîtier

Prérequis : Debian/Ubuntu 64 bits, Docker Engine avec Compose v2, et un disque
de données d’au moins 160 Go pour le profil pruned recommandé à 100 Go.

Chemin clé en main avec un disque déjà monté (le script ne formate rien) :

```bash
./scripts/revive.sh --bitcoin-data /srv/nodi-data/bitcoin
```

Pour reprendre le datadir d’un NOD-I v1 et activer explicitement le mineur dans
le même lancement :

```bash
./scripts/revive.sh \
  --bitcoin-data /srv/nodi-data/hdd/app-data/btc/.bitcoin \
  --miner-address bc1q_votre_adresse
```

Le lancement manuel reste possible avec `./scripts/bootstrap.sh`, puis
`docker compose up -d --build`.

### Déploiement d’images préconstruites

Construire sur le boîtier coûte plusieurs Go d’écriture eMMC par mise à jour.
`deploy.sh` construit sur la station de travail (ARM64, ou multi-arch vers un
registre) et n’envoie que les images :

```bash
cp .env.deploy.example .env.deploy
$EDITOR .env.deploy
./deploy.sh --dry-run
./deploy.sh                  # build arm64 + transfert SSH + redémarrage
./deploy.sh --push           # multi-arch arm64/amd64 vers NODI_REGISTRY
./deploy.sh --no-build       # compose et scripts seulement
./deploy.sh --with-screen    # installe aussi l’agent d’écran Go
```

Le script élague images et cache sur le boîtier puis vérifie `/api/health`.
Détails dans [le runbook](docs/RUNBOOK.md#mise-à-jour).

Le cockpit devient disponible sur `http://ADRESSE_DU_BOITIER:8080`. Le port P2P
Bitcoin `8333` est publié ; le RPC `8332` reste uniquement sur le réseau Docker
privé. Les données survivent aux redémarrages dans le volume `bitcoin-data` ou
le datadir hôte choisi avec `BITCOIN_DATA_PATH`, ainsi que dans `store-data` et
`miner-data`.

Consultez [le runbook](docs/RUNBOOK.md) avant une installation réelle.

### Initialisation par script (fork `svax974`)

`scripts/init.sh` prépare ou réadapte un boîtier selon l'état voulu : mode du
nœud, mineur, écran, stockage. Sans option, c'est `--archive --miner --display`.

```bash
sudo ./scripts/init.sh                       # archive + mineur + écran
sudo ./scripts/init.sh --pruned              # nœud pruned, sans mineur ni écran
sudo ./scripts/init.sh --archive --display   # archive + écran, sans mineur
```

Le premier lancement nettoie d'abord l'ancien dispositif NOD-I
(`scripts/cleanup-legacy-nodi.sh`). Relancer le script avec d'autres options
adapte la configuration. Détails, stockage et limites : [guide d'initialisation](docs/INIT.md).

Pour remettre d’abord le cockpit et le store en ligne sans démarrer Bitcoin ni
monter un ancien disque, utilisez le
[mode récupération](docs/RUNBOOK.md#mode-cockpit-seulement). C’est le mode
recommandé pour inventorier un boîtier d’occasion ou préserver une blockchain
existante avant sauvegarde.

## Activer le mineur loterie

Le mineur ne démarre jamais implicitement. Sa probabilité de trouver un bloc
avec un CPU est extrêmement faible et son coût électrique peut dépasser tout
gain éventuel.

```bash
./scripts/configure-miner.sh bc1q_votre_adresse
docker compose --profile miner up -d --build lottery-miner
```

Le seuil thermique par défaut est 75 °C et le nombre de threads par défaut est
1. Les détails et l’arrêt d’urgence sont dans [le runbook](docs/RUNBOOK.md#mineur-loterie).

## Créer une app pour le store

```bash
cp -R examples/hello-nodi mon-app
npm run build -w @nodi/sdk
node packages/sdk/dist/cli.js validate mon-app/app.nodi.json
```

Le fichier `app.nodi.json` décrit la source immuable, les permissions, les
ressources et le healthcheck. Une app entre comme `candidate`, puis la
communauté inspecte son code et vote. Une approbation produit seulement une
demande d’installation auditable : le MVP n’exécute jamais un Compose distant
depuis une requête HTTP.

- [Guide SDK](docs/SDK.md)
- [Règles de gouvernance](docs/GOVERNANCE.md)
- [Exemple complet](examples/hello-nodi/app.nodi.json)
- [JSON Schema](packages/sdk/schema/app-manifest.schema.json)

## Écran physique 320×240

L’agent Go rend la même image sans numpy ni Pillow, avec un binaire statique et
environ 5 Mo de RSS au lieu de 18. Il demande Go 1.25+ sur la station de
compilation ; le boîtier n’a besoin que du binaire.

```bash
make screen-test
make screen-preview-go   # → hardware/screen-agent/preview-go.png
```

L’agent Python historique reste disponible pour comparer les rendus :

```bash
python3 -m venv .venv-screen
.venv-screen/bin/pip install -r hardware/screen-agent/requirements-preview.txt
.venv-screen/bin/python hardware/screen-agent/screen_agent.py \
  --fixture hardware/screen-agent/fixture.json \
  --output hardware/screen-agent/preview.png
```

Sur le boîtier, suivez [le guide écran](docs/HARDWARE_SCREEN.md) pour activer
le tactile de l’agent Go. Les pages Bitcoin, Mineur, Réglages et
[Visage](docs/FACE_SCREEN.md) sont accessibles par balayage. La veille, la page
d’accueil et la commande du mineur configuré
sont aussi disponibles dans les [réglages web protégés](docs/RUNBOOK.md#réglages-protégés).

## Architecture et documentation

- [Architecture et limites](docs/ARCHITECTURE.md)
- [Parcours UX Stark](docs/UX.md)
- [Sécurité et modèle de menace](docs/SECURITY.md)
- [Exploitation, sauvegarde et restauration](docs/RUNBOOK.md)
- [Matériel NOD-I v1 et récupération](docs/HARDWARE_NODI_V1.md)
- [Contribution](CONTRIBUTING.md)
- [Index pour LLM](llms.txt)
- [Convention pour agents](AGENTS.md)

Validation complète :

```bash
npm run check
docker compose config --quiet
```

## Ce qui est réellement implémenté

| Capacité | État MVP | Limite connue |
|---|---|---|
| Bitcoin Core | image ARM64/AMD64, reprise et pruning d’un datadir 783 Go validés sur NOD-I v1 | synchronisation à tester sur les autres révisions |
| Mineur loterie | build ARM64 validé, opt-in, pool joignable et capteur thermique testé | activation réelle requiert une adresse de payout |
| Store | catalogue, validation, propositions, vote, audit | identité locale non résistante aux attaques Sybil |
| Installation d’app | demande enregistrée après approbation | packaging/revue encore manuels |
| Écran | agents Go et Python, rendu PNG et pilote ST7789 validés sur un boîtier NOD-I v1 | tactile Go via Linux evdev, à valider sur le boîtier |

## Origine et licence

Ce projet est indépendant et non officiel. Les dépôts de
[l’organisation NOD-I](https://github.com/NOD-I) sont des références
historiques ; leurs binaires opaques et scripts destructifs ne sont pas repris.
Les contributions de ce dépôt sont sous [licence MIT](LICENSE). cpuminer est
construit depuis sa source GPL-2.0 et conserve sa licence dans son image.
