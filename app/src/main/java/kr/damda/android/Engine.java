package kr.damda.android;

import android.content.Context;
import org.json.JSONObject;
import org.json.JSONException;

import java.io.*;
import java.nio.charset.StandardCharsets;
import java.nio.file.Files;
import java.util.Map;
import java.util.concurrent.ConcurrentHashMap;
import java.util.concurrent.ExecutorService;
import java.util.concurrent.Executors;
import java.util.concurrent.atomic.AtomicBoolean;

/** Owns a private worker for the lifetime of a single UI session. */
final class Engine {
    interface Listener { void reply(JSONObject result); }
    private final Context context;
    private final Storage storage;
    private final Listener listener;
    private final ExecutorService input = Executors.newSingleThreadExecutor();
    private final ExecutorService copies = Executors.newFixedThreadPool(2);
    private final Map<String,AtomicBoolean> active = new ConcurrentHashMap<>();
    private final Map<String,Storage.Saved> saved = new ConcurrentHashMap<>();
    private final Map<Long,JSONObject> pending = new ConcurrentHashMap<>();
    private volatile boolean closed, failed;
    private BufferedWriter writer;
    private File work;

    Engine(Context context, Storage storage, Listener listener) {
        this.context = context.getApplicationContext();
        this.storage = storage;
        this.listener = listener;
    }

    Storage.Saved get(String id) { return saved.get(id); }

    static JSONObject message(long seq, String type, Object data) {
        try { return new JSONObject().put("seq",seq).put("type",type).put("data",data); }
        catch (JSONException e) { throw new IllegalArgumentException(e); }
    }

    private void start() throws IOException {
        File home = new File(context.getNoBackupFilesDir(), "runtime");
        if (!home.isDirectory() && !home.mkdirs()) throw new IOException();
        File downloader = new File(home,"yt-dlp");
        // Install from the signed APK, never from code supplied by a web page.
        File copy = File.createTempFile("yt-dlp-", ".part", home);
        try {
            try (InputStream in = context.getAssets().open("yt-dlp");
                 OutputStream out = new FileOutputStream(copy)) {
                Storage.copy(in,out,new AtomicBoolean());
            }
            if (!copy.setReadOnly() || !copy.renameTo(downloader)) throw new IOException();
        } finally { copy.delete(); }
        File cache = context.getCacheDir();
        File[] stale = cache.listFiles(f -> f.getName().startsWith("damda-session-")
                && System.currentTimeMillis()-f.lastModified() > 86400000L);
        if (stale != null) for (File old : stale) erase(old);
        work = Files.createTempDirectory(cache.toPath(),"damda-session-").toFile();
        File bin = new File(context.getApplicationInfo().nativeLibraryDir);
        Process process = new ProcessBuilder(new File(bin,"libdamda.so").getPath(),
                bin.getPath(),home.getPath(),work.getPath()).directory(work)
                .redirectError(ProcessBuilder.Redirect.to(new File("/dev/null"))).start();
        writer = new BufferedWriter(new OutputStreamWriter(process.getOutputStream(),StandardCharsets.UTF_8));
        new Thread(() -> read(process),"Damda-results").start();
    }

    private void read(Process process) {
        try (BufferedReader stream = new BufferedReader(new InputStreamReader(
                process.getInputStream(), StandardCharsets.UTF_8))) {
            String line;
            while ((line=stream.readLine())!=null) {
                JSONObject response = new JSONObject(line);
                long seq = response.getLong("seq");
                JSONObject request = pending.get(seq);
                if (request == null || closed) continue;
                String type = response.getString("type");
                if ("progress".equals(type)) {
                    listener.reply(response);
                    continue;
                }
                pending.remove(seq);
                String id = request.optString("id");
                if ("file".equals(type)) {
                    String name = response.getString("data");
                    copies.execute(() -> publish(seq,id,name));
                } else {
                    if ("download".equals(request.optString("op"))) active.remove(id);
                    listener.reply(response);
                }
            }
        } catch (IOException | JSONException e) {
            process.destroy();
        } finally {
            unavailable();
            if (closed) erase(work);
        }
    }

    private void unavailable() {
        failed = true;
        for (Map.Entry<Long,JSONObject> entry : pending.entrySet()) {
            if (pending.remove(entry.getKey()) != null && !closed)
                listener.reply(message(entry.getKey(),"error","다운로드 도구를 실행하지 못했습니다. 앱을 다시 열어 주세요."));
        }
    }

    void command(JSONObject request) {
        if (closed) return;
        long seq = request.optLong("seq");
        String op = request.optString("op");
        String id = request.optString("id");
        if ("stop".equals(op)) {
            AtomicBoolean signal = active.get(id);
            if (signal != null) signal.set(true);
            if (request.optBoolean("forget")) saved.remove(id);
        } else if ("download".equals(op)) active.put(id,new AtomicBoolean());
        pending.put(seq,request);
        input.execute(() -> {
            try {
                if (failed || closed) { unavailable(); return; }
                if (writer == null) start();
                writer.write(request.toString());
                writer.newLine();
                writer.flush();
            } catch (IOException | RuntimeException e) { unavailable(); }
        });
    }

    private void publish(long seq, String id, String name) {
        File dir = new File(work,Long.toString(seq));
        AtomicBoolean signal = active.get(id);
        JSONObject result;
        try {
            File source = new File(dir,name);
            if (closed || signal == null || !source.isFile() || !source.getCanonicalFile().getParentFile().equals(dir.getCanonicalFile())
                    || !source.getName().equals(name)) throw new IOException();
            JSONObject state = new JSONObject().put("stage","저장 중").put("percent",97).put("speed",0);
            listener.reply(message(seq,"progress",state).put("id",id));
            Storage.Saved file = storage.publish(source,signal);
            saved.put(id,file);
            result = message(seq,"result",file.name);
        } catch (Exception e) {
            result = message(seq,"error",signal != null && signal.get() ? "작업을 취소했습니다."
                    : "저장 공간과 폴더 권한을 확인한 뒤 다시 시도해 주세요.");
        } finally {
            active.remove(id);
            erase(dir);
        }
        if (!closed) listener.reply(result);
    }

    private static void erase(File file) {
        if (file == null) return;
        if (file.isDirectory() && !Files.isSymbolicLink(file.toPath())) {
            File[] children = file.listFiles();
            if (children != null) for (File child : children) erase(child);
        }
        file.delete();
    }

    void close() {
        closed = true;
        for (AtomicBoolean signal : active.values()) signal.set(true);
        // EOF asks the worker to cancel subprocess groups and clean temporary files.
        input.execute(() -> {
            if (writer != null) {
                try { writer.close(); } catch (IOException ignored) { }
            }
            if (failed) erase(work);
        });
        input.shutdown();
        copies.shutdown();
    }
}
