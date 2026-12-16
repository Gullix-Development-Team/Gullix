package top.gullix.gullix_desktop

import android.app.*
import android.content.Context
import android.content.Intent
import android.net.ConnectivityManager
import android.net.Network
import android.net.VpnService
import android.os.Build
import android.os.Handler
import android.os.Looper
import android.os.SystemClock
import android.util.Log
import java.io.File
import java.util.concurrent.atomic.AtomicReference
import kotlin.concurrent.thread

/** Owns the managed process across Flutter engine recreation. State transitions run on main. */
class CoreService : Service() {
    data class StartFailure(val stage: String?, val exitCode: Int)

    private val main = Handler(Looper.getMainLooper())
    private val prefs by lazy { getSharedPreferences(TAG, MODE_PRIVATE) }
    private var child: Process? = null
    private var stopping = false
    private var recovering = false
    private var attempts = 0
    private var readyAt = 0L
    private lateinit var path: String
    private val stopped = mutableListOf<() -> Unit>()
    private val network = object : ConnectivityManager.NetworkCallback() {
        override fun onAvailable(network: Network) {
            main.post {
                if (active === this@CoreService && state == "running") {
                    Log.i(TAG, "Default network available")
                    events?.invoke("GULLIX_NETWORK")
                }
            }
        }
    }

    override fun onBind(intent: Intent?) = null

    override fun onStartCommand(intent: Intent?, flags: Int, startId: Int): Int {
        if (active === this) return START_STICKY
        // A sticky restart has no Intent. Never restore after an explicit stop.
        path = prefs.getString(PATH, null) ?: run {
            stopSelf()
            return START_NOT_STICKY
        }
        active = this
        state = "starting"
        recovering = intent == null
        try {
            startForeground(603, notification())
        } catch (e: RuntimeException) {
            Log.w(TAG, "Foreground service unavailable", e)
            shutdown()
            return START_NOT_STICKY
        }
        runCatching { getSystemService(ConnectivityManager::class.java).registerDefaultNetworkCallback(network) }
        launch()
        return START_STICKY
    }

    private fun launch() {
        if (stopping || child != null) return
        state = "starting"
        readyAt = 0L
        val process = try {
            ProcessBuilder(File(applicationInfo.nativeLibraryDir, "libgullix_core.so").path,
                "--data-dir", path, "--no-pause", "--managed").apply {
                directory(File(path))
                environment()["GULLIX_DIAGNOSTIC_EVENTS"] = "1"
            }.start()
        } catch (e: Exception) {
            Log.w(TAG, "Unable to launch core", e)
            failed(-1)
            return
        }
        child = process
        main.postDelayed({
            if (child === process && readyAt == 0L) terminate(process)
        }, 12000)
        thread(name = "Gullix ready") {
            runCatching {
                process.inputStream.bufferedReader().forEachLine { line ->
                    if (line == "GULLIX_CORE_READY") {
                        val vpn = tunEnabled()
                        main.post {
                            if (child === process && !stopping) {
                                readyAt = SystemClock.elapsedRealtime()
                                state = "running"
                                recovering = true
                                Log.i(TAG, "Core ready")
                                if (vpn) restoreVpn()
                                complete(true)
                            }
                        }
                    }
                }
            }
        }
        val startStage = AtomicReference<String>()
        val diagnostics = thread(name = "Gullix diagnostics") {
            runCatching {
                process.errorStream.bufferedReader().forEachLine { line ->
                    if (line.startsWith("GULLIX_DIAGNOSTIC ") && line.length <= 138) {
                        main.post { if (child === process) events?.invoke(line) }
                    } else if (line.startsWith(START_ERROR_PREFIX)) {
                        val stage = line.removePrefix(START_ERROR_PREFIX)
                        if (stage in startErrorStages) startStage.compareAndSet(null, stage)
                    }
                }
            }
        }
        thread(name = "Gullix exit") {
            val code = process.waitFor()
            // The process may exit before the diagnostics worker reads its last line.
            diagnostics.join(250)
            val failure = StartFailure(startStage.get(), code)
            main.post {
                if (child === process) {
                    child = null
                    if (stopping) finishStop() else failed(code, failure.takeIf { readyAt == 0L })
                }
            }
        }
    }

    private fun failed(code: Int, startFailure: StartFailure? = null) {
        Log.w(TAG, "Unexpected core exit: $code")
        GullixVpnService.stop()
        if (readyAt != 0L && SystemClock.elapsedRealtime() - readyAt >= 60000) attempts = 0
        val delay = retries.getOrNull(attempts++)
        if (recovering && delay != null) {
            state = "starting"
            main.postDelayed({ launch() }, delay)
        } else shutdown(startFailure)
        events?.invoke("GULLIX_EXIT $code")
    }

    private fun tunEnabled(): Boolean = runCatching {
        var tun = false
        File(path, "config/core.ini").useLines { lines ->
            lines.any { raw ->
                val line = raw.trim()
                if (line.startsWith("[")) tun = line == "[TunConfig]"
                tun && line.substringBefore('=').trim() == "On" &&
                    line.substringAfter('=').trim().equals("true", true)
            }
        }
    }.getOrDefault(false)

    private fun restoreVpn() {
        try {
            if (VpnService.prepare(this) != null) return
            val intent = Intent(this, GullixVpnService::class.java)
                .putExtra(GullixVpnService.SOCKET, File(path, "vpn.sock").path)
            if (Build.VERSION.SDK_INT >= 26) startForegroundService(intent) else startService(intent)
        } catch (e: RuntimeException) {
            Log.w(TAG, "VPN restore unavailable", e)
        }
    }

    private fun terminate(process: Process) {
        runCatching { process.outputStream.close() }
        main.postDelayed({ if (child === process) process.destroy() }, 1250)
        if (Build.VERSION.SDK_INT >= 26) {
            main.postDelayed({ if (child === process) process.destroyForcibly() }, 1750)
        }
    }

    private fun shutdown(startFailure: StartFailure? = null) {
        if (stopping) return
        stopping = true
        prefs.edit().remove(PATH).apply()
        complete(false, startFailure)
        GullixVpnService.stop()
        child?.let { terminate(it) } ?: finishStop()
    }

    private fun finishStop() {
        state = "stopped"
        active = null
        stopSelf()
        stopped.toList().forEach { it() }
        stopped.clear()
    }

    override fun onDestroy() {
        stopping = true
        runCatching { getSystemService(ConnectivityManager::class.java).unregisterNetworkCallback(network) }
        if (active === this) {
            active = null
            state = "stopped"
            complete(false)
            child?.let { terminate(it) }
        }
        stopForeground(STOP_FOREGROUND_REMOVE)
        super.onDestroy()
    }

    @Suppress("DEPRECATION")
    private fun notification(): Notification {
        val title = getString(R.string.core_title)
        val builder = if (Build.VERSION.SDK_INT >= 26) {
            getSystemService(NotificationManager::class.java).createNotificationChannel(
                NotificationChannel(TAG, title, NotificationManager.IMPORTANCE_LOW))
            Notification.Builder(this, TAG)
        } else Notification.Builder(this)
        return builder.setSmallIcon(R.drawable.ic_vpn_status).setContentTitle(title)
            .setContentText(getString(R.string.core_description)).setOngoing(true)
            .setContentIntent(PendingIntent.getActivity(this, 0, Intent(this, MainActivity::class.java),
                PendingIntent.FLAG_IMMUTABLE)).build()
    }

    companion object {
        private const val TAG = "GullixCore"
        private const val PATH = "directory"
        private const val START_ERROR_PREFIX = "GULLIX_START_ERROR "
        private val startErrorStages = setOf(
            "data-directory", "config", "network", "control-interface", "tun", "internal",
        )
        private val retries = longArrayOf(1000, 3000, 10000)
        private var active: CoreService? = null
        private val waiting = mutableListOf<(Boolean, StartFailure?) -> Unit>()
        var events: ((String) -> Unit)? = null
        var state = "stopped"
            private set

        private fun complete(ok: Boolean, failure: StartFailure? = null) {
            val pending = waiting.toList()
            waiting.clear()
            pending.forEach { it(ok, failure) }
        }

        fun start(context: Context, path: String, done: (Boolean, StartFailure?) -> Unit) {
            val prefs = context.getSharedPreferences(TAG, MODE_PRIVATE)
            if (state != "stopped" && prefs.getString(PATH, null) != path) return done(false, null)
            if (state == "running") return done(true, null)
            waiting.add(done)
            Handler(Looper.getMainLooper()).postDelayed({ if (waiting.remove(done)) done(false, null) }, 15000)
            if (state == "starting") return
            state = "starting"
            prefs.edit().putString(PATH, path).apply()
            try {
                val intent = Intent(context, CoreService::class.java)
                if (Build.VERSION.SDK_INT >= 26) context.startForegroundService(intent) else context.startService(intent)
            } catch (e: RuntimeException) {
                Log.w(TAG, "Could not start service", e)
                prefs.edit().remove(PATH).apply()
                state = "stopped"
                complete(false)
            }
        }

        fun stop(context: Context, done: () -> Unit) {
            val service = active
            if (service == null) {
                context.getSharedPreferences(TAG, MODE_PRIVATE).edit().remove(PATH).apply()
                context.stopService(Intent(context, CoreService::class.java))
                state = "stopped"
                complete(false)
                done()
            } else {
                service.stopped.add(done)
                service.shutdown()
            }
        }
    }
}
