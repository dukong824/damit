package kr.damda.android;

import android.Manifest;
import android.app.Activity;
import android.app.AlertDialog;
import android.app.DownloadManager;
import android.content.ClipData;
import android.content.ClipboardManager;
import android.content.Intent;
import android.content.pm.PackageManager;
import android.graphics.Color;
import android.os.Build;
import android.os.Bundle;
import android.view.View;
import android.view.WindowInsets;
import android.webkit.*;
import android.widget.FrameLayout;

import org.json.JSONException;
import org.json.JSONObject;

import java.io.ByteArrayInputStream;
import java.io.IOException;
import java.util.ArrayList;
import java.util.Collections;
import java.util.List;

public final class MainActivity extends Activity {
    private static final String ORIGIN = "https://appassets.androidplatform.net";
    private static final int PICK = 41;
    private WebView page;
    private FrameLayout root;
    private Storage storage;
    private Engine engine;
    private boolean ready, transferring, choosingBeforeStart;
    private long choosing;
    private final List<String> shares = new ArrayList<>();

    @Override protected void onCreate(Bundle state) {
        super.onCreate(state);
        storage = new Storage(this);
        engine = new Engine(this,storage,this::reply);
        root = new FrameLayout(this);
        page = new WebView(this);
        root.addView(page,FrameLayout.LayoutParams.MATCH_PARENT,FrameLayout.LayoutParams.MATCH_PARENT);
        setContentView(root);
        if (Build.VERSION.SDK_INT >= 30) getWindow().setDecorFitsSystemWindows(false);
        if (Build.VERSION.SDK_INT >= 29) getWindow().setNavigationBarContrastEnforced(false);
        root.setOnApplyWindowInsetsListener((v, insets) -> {
            if (Build.VERSION.SDK_INT >= 30) {
                android.graphics.Insets safe = insets.getInsets(WindowInsets.Type.systemBars()
                        | WindowInsets.Type.displayCutout() | WindowInsets.Type.ime());
                v.setPadding(safe.left,safe.top,safe.right,safe.bottom);
            } else {
                v.setPadding(insets.getSystemWindowInsetLeft(),insets.getSystemWindowInsetTop(),
                        insets.getSystemWindowInsetRight(),insets.getSystemWindowInsetBottom());
            }
            return Build.VERSION.SDK_INT >= 30 ? WindowInsets.CONSUMED : insets.consumeSystemWindowInsets();
        });
        colors(getSharedPreferences("ui",MODE_PRIVATE).getBoolean("dark",false));
        if (Build.VERSION.SDK_INT >= 33) {
            getOnBackInvokedDispatcher().registerOnBackInvokedCallback(
                    android.window.OnBackInvokedDispatcher.PRIORITY_DEFAULT,this::back);
        }
        WebSettings settings = page.getSettings();
        settings.setAllowContentAccess(false);
        settings.setAllowFileAccess(false);
        settings.setMixedContentMode(WebSettings.MIXED_CONTENT_NEVER_ALLOW);
        settings.setDomStorageEnabled(true);
        settings.setJavaScriptEnabled(true);
        settings.setSupportMultipleWindows(false);
        page.setWebViewClient(new LocalContent());
        page.addJavascriptInterface(new Bridge(),"Android");
        page.loadUrl(ORIGIN + "/index.html");
        takeShare(getIntent());
    }

    private void colors(boolean dark) {
        int bg = dark ? Color.rgb(25,26,30) : Color.WHITE;
        root.setBackgroundColor(bg);
        page.setBackgroundColor(bg);
        int flags = View.SYSTEM_UI_FLAG_LAYOUT_STABLE | View.SYSTEM_UI_FLAG_LAYOUT_FULLSCREEN
                | View.SYSTEM_UI_FLAG_LAYOUT_HIDE_NAVIGATION;
        if (!dark) {
            flags |= View.SYSTEM_UI_FLAG_LIGHT_STATUS_BAR;
            if (Build.VERSION.SDK_INT >= 27) flags |= View.SYSTEM_UI_FLAG_LIGHT_NAVIGATION_BAR;
        }
        getWindow().getDecorView().setSystemUiVisibility(flags);
        root.requestApplyInsets();
    }

    // No external pages, scripts, subframes, content:// or file:// access.
    // The only network resource the WebView can display is a YouTube thumbnail.
    final class LocalContent extends WebViewClient {
        @Override public boolean shouldOverrideUrlLoading(WebView v, WebResourceRequest r) { return true; }
        @Override public WebResourceResponse shouldInterceptRequest(WebView v,WebResourceRequest request) {
            String url = request.getUrl().toString();
            if (!request.isForMainFrame() && url.matches("https://i\\.ytimg\\.com/vi/[a-zA-Z0-9_-]{11}/mqdefault\\.jpg"))
                return null;
            if (url.startsWith(ORIGIN+"/")) {
                String name = url.substring(ORIGIN.length()+1);
                String mime = null;
                switch (name) {
                    case "index.html": mime = "text/html"; break;
                    case "style.css": mime = "text/css"; break;
                    case "android.js": case "ui.js": mime = "application/javascript"; break;
                    case "mark.svg": case "media.svg": mime = "image/svg+xml"; break;
                    case "PretendardVariable.woff2": mime = "font/woff2"; break;
                }
                if (mime != null) try {
                    return new WebResourceResponse(mime,name.endsWith("woff2") ? null : "UTF-8",
                            200,"OK",Collections.singletonMap("Cache-Control","no-store"),getAssets().open("web/"+name));
                } catch (IOException ignored) { }
            }
            return new WebResourceResponse("text/plain","UTF-8",403,"Forbidden",null,new ByteArrayInputStream(new byte[0]));
        }
    }

    final class Bridge {
        @JavascriptInterface public void send(String json) {
            if (json == null || json.length()>2048) return;
            try {
                JSONObject request = new JSONObject(json);
                if (request.optLong("seq")>0) runOnUiThread(() -> handle(request));
            } catch (JSONException ignored) { }
        }
    }

    private void reply(JSONObject response) {
        runOnUiThread(() -> {
            if (page == null) return;
            String json = response.toString().replace("\u2028","\\u2028").replace("\u2029","\\u2029");
            page.evaluateJavascript("window.Damda.receive("+json+")",null);
        });
    }
    private void success(long seq,Object value) { reply(Engine.message(seq,"result",value)); }
    private void error(long seq,String message) { reply(Engine.message(seq,"error",message)); }

    private void handle(JSONObject request) {
        if (page == null) return;
        long seq = request.optLong("seq");
        String op = request.optString("op");
        String id = request.optString("id");
        try {
            switch (op) {
                case "ready": ready = true; success(seq,true); deliverShares(); return;
                case "theme":
                    boolean dark = request.optBoolean("dark");
                    getSharedPreferences("ui",MODE_PRIVATE).edit().putBoolean("dark",dark).apply();
                    colors(dark); success(seq,true); return;
                case "clipboard":
                    ClipboardManager clipboard = getSystemService(ClipboardManager.class);
                    ClipData data = clipboard.getPrimaryClip();
                    CharSequence text = data==null || data.getItemCount()==0 ? null : data.getItemAt(0).getText();
                    success(seq,text==null ? "" : text.toString()); return;
                case "folder": success(seq,storage.label()); return;
                case "choose":
                    if (transferring || choosing!=0) break;
                    choose(seq,false); return;
                case "begin":
                    if (transferring || choosing!=0) break;
                    if (storage.needsSelection()) choose(seq,true);
                    else begin(seq);
                    return;
                case "end": end(); success(seq,true); return;
                case "open":
                    if (storage.needsSelection()) {
                        error(seq,"먼저 변경 버튼을 눌러 폴더를 선택해 주세요."); return;
                    }
                    try { startActivity(storage.viewFolder()); }
                    catch (RuntimeException e) { startActivity(new Intent(DownloadManager.ACTION_VIEW_DOWNLOADS)); }
                    success(seq,true); return;
                case "file":
                    Storage.Saved file = engine.get(id);
                    if (file==null) break;
                    startActivity(file.view()); success(seq,true); return;
                case "defaults": engine.command(request); return;
                case "download": case "inspect": case "stop":
                    if (!id.matches("[A-Za-z0-9_-]{11}")) break;
                    if ("download".equals(op) && (!transferring || request.optInt("index",-1)<0)) break;
                    engine.command(request); return;
            }
        } catch (RuntimeException e) {
            error(seq,"요청을 처리할 수 없습니다. 연결된 앱이나 접근 권한을 확인해 주세요."); return;
        }
        error(seq,"올바른 요청이 아닙니다.");
    }

    private void choose(long seq,boolean before) {
        choosing = seq;
        choosingBeforeStart = before;
        if (storage.tree()!=null && Build.VERSION.SDK_INT>=29) {
            new AlertDialog.Builder(this).setTitle("저장 위치")
                    .setItems(new String[]{"다운로드 / Damda","다른 폴더 선택"},(dialog,which) -> {
                        if (which==1) launchPicker();
                        else { storage.setTree(null); finishPicker(false); }
                    }).setOnCancelListener(d -> finishPicker(true)).show();
        } else launchPicker();
    }

    private void launchPicker() {
        try { startActivityForResult(storage.picker(),PICK); }
        catch (RuntimeException e) {
            error(choosing,"폴더 선택기를 열 수 없습니다."); choosing=0;
        }
    }

    @Override protected void onActivityResult(int code,int result,Intent data) {
        super.onActivityResult(code,result,data);
        if (code!=PICK || choosing==0) return;
        if (result!=RESULT_OK || data==null || data.getData()==null) { finishPicker(true); return; }
        try { storage.setTree(data.getData()); }
        catch (RuntimeException e) {
            error(choosing,"이 폴더에 저장할 수 없습니다. 다른 폴더를 선택해 주세요."); choosing=0; return;
        }
        finishPicker(false);
    }

    private void finishPicker(boolean cancelled) {
        long seq = choosing;
        choosing = 0;
        if (choosingBeforeStart && cancelled) error(seq,"");
        else if (choosingBeforeStart) begin(seq);
        else success(seq,storage.label());
    }

    private void begin(long seq) {
        try {
            TransferService.interrupt = () -> reply(Engine.message(0,"cancel",true));
            startForegroundService(new Intent(this,TransferService.class));
            transferring = true;
            success(seq,storage.label());
        } catch (RuntimeException e) {
            TransferService.interrupt = null;
            error(seq,"앱을 화면에 연 상태에서 다운로드를 다시 시작해 주세요.");
            return;
        }
        if (Build.VERSION.SDK_INT >= 33 && checkSelfPermission(Manifest.permission.POST_NOTIFICATIONS)
                != PackageManager.PERMISSION_GRANTED && !getSharedPreferences("ui",0).getBoolean("asked",false)) {
            getSharedPreferences("ui",0).edit().putBoolean("asked",true).apply();
            requestPermissions(new String[]{Manifest.permission.POST_NOTIFICATIONS},42);
        }
    }

    private void end() {
        if (transferring) {
            transferring = false;
            TransferService.interrupt = null;
            stopService(new Intent(this,TransferService.class));
        }
    }

    @Override protected void onNewIntent(Intent intent) {
        super.onNewIntent(intent);
        takeShare(intent);
    }

    private void takeShare(Intent intent) {
        if (intent!=null && Intent.ACTION_SEND.equals(intent.getAction()) && "text/plain".equals(intent.getType())) {
            CharSequence text = intent.getCharSequenceExtra(Intent.EXTRA_TEXT);
            if (text!=null && text.length()<=128*1024) shares.add(text.toString());
            intent.removeExtra(Intent.EXTRA_TEXT);
            deliverShares();
        }
    }
    private void deliverShares() {
        if (!ready) return;
        for (String text : shares) reply(Engine.message(0,"shared",text));
        shares.clear();
    }

    private void back() {
        if (transferring) moveTaskToBack(true);
        else finish();
    }
    @Override public void onBackPressed() { back(); }

    @Override protected void onDestroy() {
        end();
        engine.close();
        root.removeView(page);
        page.removeJavascriptInterface("Android");
        page.destroy();
        page=null;
        super.onDestroy();
    }
}
