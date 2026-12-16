# Modèle de sécurité

## Actifs protégés

- intégrité de la blockchain et des données du store ;
- secrets RPC Bitcoin ;
- ressources CPU, disque et température du boîtier ;
- réseau local de l’opérateur ;
- confiance dans le catalogue communautaire.

Le MVP ne gère ni seed ni clé privée et lance Bitcoin Core avec
`-disablewallet=1`.

## Frontières

- le port web 8080 et le P2P Bitcoin 8333 sont publiés. Le port 8788 des
  réglages LCD est réservé à la boucle locale IPv4 ;
- le RPC 8332 reste sur le réseau Docker privé ;
- l’API web ne monte jamais le Docker socket ;
- le conteneur web perd toutes ses capabilities ; les entrypoints de Bitcoin,
  du mineur et de l’API ne reçoivent que les capacités nécessaires pour
  préparer leurs volumes, puis `gosu` abandonne l’identité root et ces
  capacités avant de démarrer le processus applicatif ;
- Bitcoin reçoit en plus `CAP_DAC_READ_SEARCH` pendant cette préparation afin
  de reprendre un ancien datadir root en mode `0700`. `bitcoind` s’exécute
  ensuite sous l’UID dédié `10001`, sans cette capacité ;
- le mineur est un profil Compose séparé, sans privilège et opt-in ;
- l’agent Go lit `/api/screen` et tourne sous `MemoryMax=48M` sans accès disque
  en écriture. Son jeton autorise uniquement `GET` et `PATCH` sur
  `/api/settings` par le proxy local. Le proxy Web efface les en-têtes
  réservés à l’écran ;
- le lien avatar de l’agent Go ([protocole](AVATAR_LINK.md)) est désactivé par
  défaut : sans `avatarLink` dans `screen.json`, aucun port n’est ouvert. Activé,
  il écoute une adresse explicite du réseau local (jamais un joker), exige une
  signature HMAC-SHA256 avec horodatage sur chaque requête et ne transporte que
  trois énumérations (état, humeur, pose de bouche), jamais de contenu. Il ne
  doit jamais être redirigé vers Internet ; le secret et les signatures ne sont
  jamais journalisés ;
- chaque service a une limite mémoire, un plafond de processus
  (`pids_limit`) et des journaux plafonnés (10 Mo × 3) pour qu’un journal
  bavard ne remplisse pas l’eMMC ni ne provoque un OOM global ;
- l’API tourne avec `--max-old-space-size=256` : une entrée `miner.log`
  anormalement grosse ne peut plus faire enfler le tas Node sans limite.

La page Web Réglages utilise un mot de passe haché par scrypt, un cookie
`Secure`, `HttpOnly` et `SameSite=Strict`, et la vérification de l’origine
HTTPS pour les modifications. Les autres pages du cockpit restent réservées
au LAN de confiance ou à un VPN/reverse proxy authentifié. Ne publiez jamais
le port 8080 directement sur Internet. Voir la [configuration HTTPS](RUNBOOK.md#réglages-protégés).

Le lanceur `./start_ui.sh` utilise HTTP sur `127.0.0.1` avec des données et
des identifiants de démonstration. Les trois services de démo écoutent sur
la boucle locale. Le serveur conserve la vérification d’origine et utilise
un état séparé dans `data/demo/`.

## Chaîne de dépendances

Bitcoin Core 32.1 est téléchargé depuis `bitcoincore.org` et son archive est
vérifiée par SHA-256 pour ARM64 et AMD64. Les sommes sont issues du fichier
officiel [SHA256SUMS](https://bitcoincore.org/bin/bitcoin-core-32.1/SHA256SUMS).

Le mineur utilise [pooler/cpuminer](https://github.com/pooler/cpuminer) au
commit `8da0556cec32819d967734527a8e0f1d8efb0671`. Il est compilé pendant le build ;
aucun ancien binaire NOD-I opaque n’est copié. Sa licence GPL-2.0 est embarquée
dans l’image finale.

Les images de base et dépendances npm sont épinglées à une version, mais pas
encore à un digest de contenu. Une release candidate devra pinner les digests,
publier une SBOM et faire vérifier les builds par CI.

## Menaces et réponses

| Menace | Réponse MVP | Risque restant |
|---|---|---|
| vol du secret RPC | réseau privé, `.env` mode 0600, secret aléatoire | accès root au boîtier |
| app malveillante | manifeste, source épinglée, vote, revue manuelle | sandbox de packaging future |
| faux votes | hachage et déduplication locale | identité non authentifiée/Sybil |
| surchauffe minage | 1 thread, seuil 75 °C, pause automatique | capteur absent ou mal monté |
| corruption store | écriture atomique, échec fermé | sauvegarde opérateur requise |
| épuisement disque | prune 100000 MiB, métriques disque, journaux plafonnés | pas encore d’alerte prédictive |
| journal qui remplit l’eMMC | rotation Docker 10 Mo × 3, journald 200 Mo, `miner.log` plafonné | pas de supervision de l’espace restant |
| RPC lent pendant la validation | timeout 15 s puis dernier état connu marqué `stale` | un RPC bloqué reste invisible au-delà de 5 min |

## Signaler une faille

N’ouvrez pas immédiatement une issue publique avec un secret ou un exploit
opérationnel. Utilisez les GitHub Security Advisories du dépôt, puis fournissez
la version, l’architecture, l’impact et une reproduction minimale expurgée.
