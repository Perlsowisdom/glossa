# Plugin exception to the GNU Affero General Public License

Copyright (C) 2026 Jesse Perl

Glossa is licensed under the GNU Affero General Public License, version 3 only (see the file `LICENSE`). This file gives an additional permission under section 7 of that licence. It is plain wording meant to be clear, and it is not legal advice.

## The permission

As a special exception, the copyright holder gives you permission to treat a plugin as an independent work, and not as a work based on Glossa, when the plugin talks to Glossa only through Glossa's documented plugin interface. That interface is:

- the plugin API described in `docs/plugins.md`;
- the type declarations in `docs/glossa.d.ts`; and
- the plugin runtime those documents describe (the `glossa` object, the plugin manifest, and the calls and messages between a plugin and Glossa).

The author of such a plugin may license and distribute it under any terms they choose, including terms that are not open source, whether or not the plugin runs inside Glossa.

## What the permission does not cover

- It covers only that interface. A plugin that links to, imports or otherwise uses any other part of Glossa's code is not covered.
- It does not allow anyone to copy Glossa's own code, in whole or in part, into a plugin and relicense it. Copied Glossa code stays under the AGPL (or, for the files marked Apache-2.0 in `NOTICE`, under the Apache License 2.0).
- It does not change the licence of Glossa itself, and it gives no permission for a modified version of Glossa to be offered under other terms.

## If you make a modified version of Glossa

If you modify Glossa, you may extend this exception to your modified version, or you may remove it. If you remove it, delete this paragraph and the notice in `NOTICE` that refers to it.
