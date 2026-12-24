package kr.damda.android;

import android.app.Notification;
import android.app.NotificationChannel;
import android.app.NotificationManager;
import android.app.PendingIntent;
import android.app.Service;
import android.content.Intent;
import android.os.IBinder;
import android.os.PowerManager;

/** Keep the user-initiated transfer alive while the activity is minimized. */
public final class TransferService extends Service {
    private static final String CHANNEL = "transfers";
    private static final int ID = 71;
    private PowerManager.WakeLock lock;
    static Runnable interrupt;

    @Override public void onCreate() {
        super.onCreate();
        NotificationManager manager = getSystemService(NotificationManager.class);
        manager.createNotificationChannel(new NotificationChannel(CHANNEL,"다운로드",NotificationManager.IMPORTANCE_LOW));
        PendingIntent show = PendingIntent.getActivity(this,0,new Intent(this,MainActivity.class),
                PendingIntent.FLAG_IMMUTABLE | PendingIntent.FLAG_UPDATE_CURRENT);
        PendingIntent cancel = PendingIntent.getService(this,1,
                new Intent(this,TransferService.class).setAction("kr.damda.android.STOP"),
                PendingIntent.FLAG_IMMUTABLE | PendingIntent.FLAG_UPDATE_CURRENT);
        Notification notification = new Notification.Builder(this,CHANNEL)
                .setSmallIcon(R.drawable.download).setContentTitle("Damda 다운로드 중")
                .setContentText("누르면 항목별 진행 상황을 볼 수 있습니다.")
                .setContentIntent(show).setOngoing(true).setProgress(0,0,true)
                .addAction(new Notification.Action.Builder(null,"취소",cancel).build()).build();
        startForeground(ID,notification);
        lock = getSystemService(PowerManager.class).newWakeLock(PowerManager.PARTIAL_WAKE_LOCK,"Damda:download");
        lock.acquire(6L*60*60*1000);
    }

    @Override public int onStartCommand(Intent request,int flags,int startId) {
        if (request != null && "kr.damda.android.STOP".equals(request.getAction())) {
            if (interrupt != null) interrupt.run(); else stopSelf();
        }
        return START_NOT_STICKY;
    }

    @Override public void onTimeout(int startId,int fgsType) {
        if (interrupt != null) interrupt.run();
        stopSelf();
    }

    @Override public void onDestroy() {
        if (lock != null && lock.isHeld()) lock.release();
        stopForeground(STOP_FOREGROUND_REMOVE);
        super.onDestroy();
    }

    @Override public IBinder onBind(Intent intent) { return null; }
}
