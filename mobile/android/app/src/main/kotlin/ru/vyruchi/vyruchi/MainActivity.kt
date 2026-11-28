package ru.vyruchi.vyruchi

import android.Manifest
import android.app.Notification
import android.app.NotificationChannel
import android.app.NotificationManager
import android.app.PendingIntent
import android.content.Intent
import android.content.pm.PackageManager
import android.os.Build
import io.flutter.embedding.android.FlutterActivity
import io.flutter.embedding.engine.FlutterEngine
import io.flutter.plugin.common.MethodChannel

class MainActivity : FlutterActivity() {
    private var permissionRequest: MethodChannel.Result? = null

    override fun configureFlutterEngine(flutterEngine: FlutterEngine) {
        super.configureFlutterEngine(flutterEngine)
        MethodChannel(flutterEngine.dartExecutor.binaryMessenger, "ru.vyruchi.vyruchi/notices")
            .setMethodCallHandler { call, result ->
                val manager = getSystemService(NotificationManager::class.java)
                when (call.method) {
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
                        if (id != null && manager.areNotificationsEnabled()) publish(manager, id)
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

    private fun publish(manager: NotificationManager, id: String) {
        val open = Intent(this, MainActivity::class.java).addFlags(Intent.FLAG_ACTIVITY_SINGLE_TOP)
        val touch = PendingIntent.getActivity(this, 0, open, PendingIntent.FLAG_IMMUTABLE)
        val builder = if (Build.VERSION.SDK_INT >= Build.VERSION_CODES.O) {
            manager.createNotificationChannel(NotificationChannel(CHANNEL, "События Выручи", NotificationManager.IMPORTANCE_DEFAULT))
            Notification.Builder(this, CHANNEL)
        } else {
            @Suppress("DEPRECATION")
            Notification.Builder(this)
        }
        val notice = builder.setSmallIcon(android.R.drawable.ic_dialog_info)
            .setContentTitle("Выручи")
            .setContentText("В приложении новое событие")
            .setVisibility(Notification.VISIBILITY_PRIVATE)
            .setAutoCancel(true)
            .setContentIntent(touch)
            .build()
        manager.notify(id.hashCode(), notice)
    }

    companion object {
        private const val NOTICE_PERMISSION = 9401
        private const val CHANNEL = "vyruchi-order-events"
    }
}
