package ru.vyruchi.vyruchi

import android.Manifest
import android.content.Context
import android.content.Intent
import android.content.pm.PackageManager
import android.os.Build
import android.os.SystemClock
import com.google.firebase.FirebaseApp
import com.google.firebase.messaging.FirebaseMessaging
import io.flutter.embedding.android.FlutterActivity
import io.flutter.embedding.engine.FlutterEngine
import io.flutter.plugin.common.MethodChannel
import java.util.UUID

class MainActivity : FlutterActivity() {
    private var permissionRequest: MethodChannel.Result? = null

    override fun getInitialRoute(): String? =
        if (intent?.opensInbox() == true) "/demo?inbox=1" else super.getInitialRoute()

    override fun onNewIntent(intent: Intent) {
        super.onNewIntent(intent)
        if (intent.opensInbox()) {
            flutterEngine?.navigationChannel?.pushRouteInformation(
                "/demo?inbox=${SystemClock.elapsedRealtimeNanos()}"
            )
        }
    }

    private fun Intent.opensInbox(): Boolean = getStringExtra("open_inbox") == "true"

    override fun configureFlutterEngine(flutterEngine: FlutterEngine) {
        super.configureFlutterEngine(flutterEngine)
        val manager = NoticeTray.manager(this)
        val preferences = getSharedPreferences(NoticeTray.PREFERENCES, Context.MODE_PRIVATE)
        val installation = preferences.getString("installation", null) ?: UUID.randomUUID().toString().also {
            preferences.edit().putString("installation", it).apply()
        }
        val configured = FirebaseApp.getApps(this).isNotEmpty()
        MethodChannel(flutterEngine.dartExecutor.binaryMessenger, "ru.vyruchi.vyruchi/notices")
            .setMethodCallHandler { call, result ->
                when (call.method) {
                    "settings" -> result.success(mapOf(
                        "installation" to installation,
                        "configured" to configured,
                        "allowed" to manager.areNotificationsEnabled(),
                        "profile" to preferences.getString("profile", null),
                    ))
                    "profile" -> {
                        val profile = call.arguments as? String
                        val editor = preferences.edit()
                        if (profile == null) editor.remove("profile") else editor.putString("profile", profile)
                        editor.apply()
                        if (profile == null) manager.cancelAll()
                        result.success(null)
                    }
                    "token" -> {
                        if (!configured || !manager.areNotificationsEnabled()) {
                            result.success(null)
                        } else {
                            FirebaseMessaging.getInstance().token.addOnCompleteListener { task ->
                                if (task.isSuccessful) result.success(task.result)
                                else result.error("fcm-token", "Не удалось получить токен Firebase", null)
                            }
                        }
                    }
                    "request" -> {
                        if (Build.VERSION.SDK_INT >= 33 &&
                            checkSelfPermission(Manifest.permission.POST_NOTIFICATIONS) != PackageManager.PERMISSION_GRANTED
                        ) {
                            if (permissionRequest != null) {
                                result.success(false)
                            } else {
                                permissionRequest = result
                                requestPermissions(arrayOf(Manifest.permission.POST_NOTIFICATIONS), NOTICE_PERMISSION)
                            }
                        } else {
                            result.success(manager.areNotificationsEnabled())
                        }
                    }
                    "show" -> {
                        val id = call.arguments as? String
                        if (!configured && id != null) NoticeTray.publish(this, id)
                        result.success(null)
                    }
                    else -> result.notImplemented()
                }
            }
    }

    override fun onRequestPermissionsResult(
        requestCode: Int,
        permissions: Array<out String>,
        grantResults: IntArray,
    ) {
        super.onRequestPermissionsResult(requestCode, permissions, grantResults)
        if (requestCode == NOTICE_PERMISSION) {
            permissionRequest?.success(grantResults.firstOrNull() == PackageManager.PERMISSION_GRANTED)
            permissionRequest = null
        }
    }

    companion object {
        private const val NOTICE_PERMISSION = 9401
    }
}
