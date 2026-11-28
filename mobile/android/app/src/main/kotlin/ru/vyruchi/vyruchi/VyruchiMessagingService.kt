package ru.vyruchi.vyruchi

import android.app.Notification
import android.app.NotificationChannel
import android.app.NotificationManager
import android.app.PendingIntent
import android.content.Context
import android.content.Intent
import android.os.Build
import com.google.firebase.messaging.FirebaseMessagingService
import com.google.firebase.messaging.RemoteMessage

class VyruchiMessagingService : FirebaseMessagingService() {
    override fun onMessageReceived(message: RemoteMessage) {
        if (message.data["open_inbox"] == "true" &&
            getSharedPreferences(NoticeTray.PREFERENCES, Context.MODE_PRIVATE).contains("profile")
        ) {
            NoticeTray.publish(this, NoticeTray.CHANNEL)
        }
    }
}

object NoticeTray {
    const val PREFERENCES = "vyruchi-notices"
    const val CHANNEL = "vyruchi-order-events"

    fun manager(context: Context): NotificationManager {
        val manager = context.getSystemService(NotificationManager::class.java)
        if (Build.VERSION.SDK_INT >= Build.VERSION_CODES.O) {
            val channel = NotificationChannel(CHANNEL, "События Выручи", NotificationManager.IMPORTANCE_DEFAULT)
            channel.lockscreenVisibility = Notification.VISIBILITY_PRIVATE
            manager.createNotificationChannel(channel)
        }
        return manager
    }

    fun publish(context: Context, tag: String) {
        val manager = manager(context)
        if (!manager.areNotificationsEnabled()) return
        val open = Intent(context, MainActivity::class.java)
            .addFlags(Intent.FLAG_ACTIVITY_SINGLE_TOP)
            .putExtra("open_inbox", "true")
        val touch = PendingIntent.getActivity(context, 0, open, PendingIntent.FLAG_IMMUTABLE)
        val builder = if (Build.VERSION.SDK_INT >= Build.VERSION_CODES.O) {
            Notification.Builder(context, CHANNEL)
        } else {
            @Suppress("DEPRECATION")
            Notification.Builder(context)
        }
        val notice = builder.setSmallIcon(R.drawable.ic_notice)
            .setContentTitle("Выручи")
            .setContentText("В приложении новое событие")
            .setVisibility(Notification.VISIBILITY_PRIVATE)
            .setAutoCancel(true)
            .setContentIntent(touch)
            .build()
        manager.notify(tag, 0, notice)
    }
}
