package io.github.perlsowisdom.glossa

import android.app.Application
import android.system.Os
import io.github.perlsowisdom.glossa.core.mobile.Core
import io.github.perlsowisdom.glossa.core.mobile.Events
import io.github.perlsowisdom.glossa.core.mobile.Mobile
import java.util.TimeZone
import java.util.concurrent.Executors

/** Holds the one Go core for as long as the process lives. */
class GlossaApp : Application() {
    /** Commands run off the main thread, several at once, as on the desktop. */
    val work = Executors.newCachedThreadPool()

    /** Where the core's events go: the window that is open, if any. */
    @Volatile
    var listener: ((String, String) -> Unit)? = null

    private var started: Core? = null

    /** Starts the core on first use. It opens the library, so never call this on the main thread. */
    @Synchronized
    fun core(): Core = started ?: run {
        // Go reads these when its library loads, which is at the first use of Mobile.
        Os.setenv("HOME", filesDir.absolutePath, true)
        Os.setenv("TMPDIR", cacheDir.absolutePath, true)
        Mobile.start(
            filesDir.absolutePath,
            TimeZone.getDefault().id,
            object : Events {
                override fun emit(name: String, data: String) {
                    listener?.invoke(name, data)
                }
            },
        ).also { started = it }
    }
}
