package all

import "github.com/Perlsowisdom/glossa/internal/command"

// applyPolicy sets what the surfaces need to know about every command: whether it changes anything,
// whether it takes a secret and whether only the interface uses it. A pattern is a command ID or an
// area with ".*". MarkWrites, MarkSecret and MarkInternal panic for a pattern that matches nothing, so a
// renamed command cannot silently lose its mark. A command added later is public, read-only and not
// secret until it is listed here, and the test in policy_test.go checks the rules for all of them.
func applyPolicy(r *command.Registry) {
	// Commands that change something other than library.db: settings, the system keychain, files, the
	// network-installed Bibles and plugins, a sync folder. (Commands that change library.db say so where
	// they are defined.)
	r.MarkWrites(
		"apibible.clear_key", "apibible.set_key",
		"assistant.draft.discard", "assistant.draft.save", "assistant.draft.stage",
		"backup.auto", "backup.create",
		"bible.get", "bible.install", "bible.remove", "bible.set_licence", "bible.sources",
		"connect.clear_key", "connect.set_key",
		"connect.sync.now", "connect.sync.resolve", "connect.sync.start",
		"dbl.clear_credentials", "dbl.download", "dbl.set_credentials",
		"export.data", "highlight.export",
		"plugin.add_back", "plugin.all_off", "plugin.clear_secret", "plugin.disable", "plugin.enable",
		"plugin.install", "plugin.invoke", "plugin.set_secret", "plugin.set_setting",
		"problems.dismiss", "problems.log", "problems.save", "problems.settings",
		"search.index", "search.rebuild",
		"store.install",
		"sync.automatic", "sync.books", "sync.compact", "sync.conflicts.dismiss", "sync.fetch",
		"sync.forget_device", "sync.setup", "sync.stop", "sync.unlock", "sync.use_plugin",
		"update.install",
	)

	// Commands that take a key, token or password. Over MCP they are never offered and run_command refuses
	// them: the secret would pass through the other app's model. The CLI keeps them.
	r.MarkSecret(
		"apibible.set_key",
		"assistant.config.set", // takes the assistant's key
		"connect.set_key",
		"dbl.set_credentials",
		"plugin.set_secret",
		"sync.password.strength", "sync.preview", "sync.setup", "sync.unlock", // take the sync password
	)

	// Commands only the interface or Glossa itself uses.
	r.MarkInternal(
		"app.*", "assistant.*", "problems.*", "connect.*",
		"plugin.invoke", "plugin.reply", "plugin.menu",
		// A model must not install plugins or turn them on or off for the person: the install screen is
		// where they see what a plugin asks for.
		"plugin.install", "plugin.enable", "plugin.disable", "plugin.all_off", "plugin.add_back",
		"plugin.remove", "plugin.set_setting", "plugin.clear_secret", "store.install",
		// A model must not grant itself rights: the licence of a book or Bible is the person's decision.
		"library.set_licence", "bible.set_licence",
		// Glossa runs these itself.
		"update.*", "backup.auto", "sync.auto", "export.print", "search.cancel", "book.set_position",
	)
}
