package io.github.perlsowisdom.glossa

import android.content.ActivityNotFoundException
import android.content.Intent
import android.net.Uri
import android.os.Bundle
import android.util.Log
import android.webkit.ConsoleMessage
import android.webkit.JavascriptInterface
import android.webkit.RenderProcessGoneDetail
import android.webkit.WebChromeClient
import android.webkit.WebResourceRequest
import android.webkit.WebResourceResponse
import android.webkit.WebView
import android.webkit.WebViewClient
import android.widget.FrameLayout
import androidx.activity.ComponentActivity
import androidx.activity.OnBackPressedCallback
import androidx.core.view.ViewCompat
import androidx.core.view.WindowInsetsCompat
import androidx.webkit.WebViewAssetLoader
import org.json.JSONObject
import java.util.concurrent.atomic.AtomicBoolean

private const val HOST = "appassets.androidplatform.net"
private val ready = AtomicBoolean()

/** The window: the desktop's interface in a web view, with its calls passed to the Go core (ADR 0008). */
class MainActivity : ComponentActivity() {
    private lateinit var web: WebView
    private val app get() = application as GlossaApp

    override fun onCreate(savedInstanceState: Bundle?) {
        super.onCreate(savedInstanceState)
        val assets = WebViewAssetLoader.Builder()
            .addPathHandler("/", WebViewAssetLoader.AssetsPathHandler(this))
            .build()
        web = WebView(this).apply {
            setBackgroundColor(getColor(R.color.page))
            settings.javaScriptEnabled = true
            settings.domStorageEnabled = true
            settings.allowFileAccess = false
            settings.allowContentAccess = false
            // The page's own messages go to the system log, where problems on a phone can be read.
            webChromeClient = object : WebChromeClient() {
                override fun onConsoleMessage(m: ConsoleMessage): Boolean {
                    Log.i("Glossa", "page: ${m.message()} (${m.sourceId()}:${m.lineNumber()})")
                    return true
                }
            }
            webViewClient = object : WebViewClient() {
                override fun onPageFinished(view: WebView, url: String) {
                    Log.i("Glossa", "page loaded")
                }

                override fun shouldInterceptRequest(view: WebView, request: WebResourceRequest): WebResourceResponse? =
                    assets.shouldInterceptRequest(request.url)

                // Only Glossa's own pages may load here, because the page can reach the core.
                override fun shouldOverrideUrlLoading(view: WebView, request: WebResourceRequest): Boolean {
                    if (request.url.host == HOST) return false
                    open(request.url)
                    return true
                }

                // Android may end the web view's process to free memory; start the window again.
                override fun onRenderProcessGone(view: WebView, detail: RenderProcessGoneDetail): Boolean {
                    recreate()
                    return true
                }
            }
            addJavascriptInterface(Bridge(), "GlossaAndroid")
        }
        val frame = FrameLayout(this)
        frame.setBackgroundColor(getColor(R.color.page))
        frame.addView(web)
        // Keep the page clear of the status bar, the gesture bar, cut-outs and the keyboard.
        ViewCompat.setOnApplyWindowInsetsListener(frame) { v, insets ->
            val i = insets.getInsets(
                WindowInsetsCompat.Type.systemBars() or WindowInsetsCompat.Type.displayCutout() or WindowInsetsCompat.Type.ime(),
            )
            v.setPadding(i.left, i.top, i.right, i.bottom)
            WindowInsetsCompat.CONSUMED
        }
        setContentView(frame)
        app.listener = { name, data -> script("window.glossaMobile&&window.glossaMobile.emit(${quote(name)},${quote(data)})") }
        onBackPressedDispatcher.addCallback(this, object : OnBackPressedCallback(true) {
            // Close what is open in the page first; with nothing left, leave the app as Home would.
            override fun handleOnBackPressed() {
                web.evaluateJavascript("!!(window.glossaMobile&&window.glossaMobile.back())") {
                    if (it != "true") moveTaskToBack(true)
                }
            }
        })
        web.loadUrl("https://$HOST/index.html")
    }

    override fun onDestroy() {
        app.listener = null
        web.destroy()
        super.onDestroy()
    }

    private fun quote(s: String) = JSONObject.quote(s)

    private fun script(js: String) = runOnUiThread {
        if (!isDestroyed) web.evaluateJavascript(js, null)
    }

    private fun open(url: Uri) {
        if (url.scheme !in setOf("http", "https", "mailto")) return
        try {
            startActivity(Intent(Intent.ACTION_VIEW, url))
        } catch (e: ActivityNotFoundException) {
            Log.w("Glossa", "nothing can open this address", e)
        }
    }

    /** What the page sees as GlossaAndroid (frontend/src/mobile.ts). */
    private inner class Bridge {
        @JavascriptInterface
        fun call(n: Int, id: String, params: String) {
            Log.d("Glossa", "call ${id.ifEmpty { "(list)" }}")
            app.work.execute {
                val (ok, text) = try {
                    val core = app.core()
                    true to if (id.isEmpty()) core.commands() else core.run(id, params)
                } catch (e: Exception) {
                    false to (e.message ?: e.toString())
                }
                // The emulator check in CI waits for this line: the page reached the core and got an answer.
                if (ok && ready.compareAndSet(false, true)) Log.i("Glossa", "core ready")
                if (!ok) Log.w("Glossa", "command $id failed")
                script("window.glossaMobile.done($n,$ok,${quote(text)})")
            }
        }

        @JavascriptInterface
        fun openURL(url: String) = runOnUiThread { open(Uri.parse(url)) }
    }
}
