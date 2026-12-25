package all

import "github.com/Perlsowisdom/glossa/internal/command"

// applyPolicy sets what the surfaces need to know about every command: whether it changes anything,
// whether it takes a secret and whether only the interface uses it. A pattern is a command ID or an
// area with ".*". MarkWrites, MarkSecret and MarkInternal panic for a pattern that matches nothing, so a
// renamed command cannot silently lose its mark. A command added later is public, read-only and not
// secret until it is listed here, and the test in policy_test.go checks the rules for all of them.
func applyPolicy(r *command.Registry) {
	// The store builds (Microsoft Store, phone) have no updater, so its commands are marked only where they exist.
	if _, ok := r.Describe("update.install"); ok {
		r.MarkWrites("update.install")
		r.MarkInternal("update.*")
	}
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
		"export.data", "highlight.export", "template.export",
		"localapi.answer", "localapi.remove", "localapi.settings",
		"plugin.add_back", "plugin.all_off", "plugin.clear_secret", "plugin.disable", "plugin.enable",
		"plugin.install", "plugin.invoke", "plugin.set_secret", "plugin.set_setting",
		"problems.dismiss", "problems.log", "problems.save", "problems.settings",
		"meaning.set_level",
		"atlas.get", "atlas.remove", "audio.settings",
		"search.index", "search.rebuild",
		"storage.free",
		"store.install",
		"sync.automatic", "sync.books", "sync.compact", "sync.conflicts.dismiss", "sync.fetch",
		"sync.forget_device", "sync.setup", "sync.stop", "sync.unlock", "sync.use_plugin",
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
		// Pictures are the interface's: other apps see a note's picture as [picture: caption] and never its bytes.
		"picture.*",
		"plugin.invoke", "plugin.reply", "plugin.menu", "plugin.forget_files",
		// A model must not install plugins or turn them on or off for the person: the install screen is
		// where they see what a plugin asks for.
		"plugin.install", "plugin.enable", "plugin.disable", "plugin.all_off", "plugin.add_back",
		"plugin.remove", "plugin.set_setting", "plugin.clear_secret", "store.install",
		// A model must not grant itself rights: the licence of a book or Bible is the person's decision.
		"library.set_licence", "bible.set_licence",
		// An app must not turn the local API on or off, answer its own question or remove apps.
		"localapi.*",
		// Glossa runs these itself.
		"audio.settings", "backup.auto", "sync.auto", "export.print", "search.cancel", "book.set_position", "book.place", "book.set_place", "book.reading_beat", "book.reading_sessions",
	)

	// Commands that return text from a book or a Bible. Over MCP, run_command passes their result through
	// the licence gate, as the core tools do (assistant.TextGate): open text goes freely, limited text only
	// up to its quoting limit, and a personal copy or a work that may not be kept not at all. A command
	// added later that returns such text is listed here; the test in policy_test.go checks it has a gate.
	r.MarkText(
		"book.section", "book.excerpt",
		"search.query", "search.refs", "search.meaning",
		"highlight.list", "highlight.export", // highlight.export: the file's text is never sent, only where it went
		"bible.read", "bible.parallel", "bible.search", "bible.grammar",
		"lexicon.lookup", "word.study", "reference.for_passage",
		"report.passage", "report.word", "report.topic",
		// The page's HTML is left out of the result; the file the command writes keeps the export rules.
		"export.preview", "export.make",
	)

	// Text commands whose result cannot be gated sensibly: refused over MCP and never listed. The core
	// tools (read_book, read_passage and the rest) cover what a model needs.
	r.MarkTextRefused(
		"book.file",                           // the PDF's bytes
		"book.verse_text",                     // text with no licence check; book.copy does that
		"book.copy",                           // copies text out of a book against the person's export limit
		"document.quote",                      // writes a quotation into a document under the export limit
		"apibible.passage", "apibible.search", // API.Bible's terms, not a licence Glossa stores
	)
}
