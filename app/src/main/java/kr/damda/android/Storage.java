package kr.damda.android;

import android.content.ContentResolver;
import android.content.ContentValues;
import android.content.Context;
import android.content.Intent;
import android.content.SharedPreferences;
import android.database.Cursor;
import android.net.Uri;
import android.os.Build;
import android.os.Environment;
import android.provider.DocumentsContract;
import android.provider.MediaStore;
import android.provider.OpenableColumns;

import java.io.File;
import java.io.FileInputStream;
import java.io.IOException;
import java.io.InputStream;
import java.io.OutputStream;
import java.util.concurrent.CancellationException;
import java.util.concurrent.atomic.AtomicBoolean;

final class Storage {
    static final int ACCESS = Intent.FLAG_GRANT_READ_URI_PERMISSION | Intent.FLAG_GRANT_WRITE_URI_PERMISSION;
    private final ContentResolver resolver;
    private final SharedPreferences prefs;
    private static final String DEFAULT_PATH = Environment.DIRECTORY_DOWNLOADS + "/Damda";

    Storage(Context context) {
        resolver = context.getContentResolver();
        prefs = context.getSharedPreferences("save", Context.MODE_PRIVATE);
    }

    Uri tree() {
        String uri = prefs.getString("tree", null);
        return uri == null ? null : Uri.parse(uri);
    }

    boolean needsSelection() { return tree() == null && Build.VERSION.SDK_INT < 29; }

    String label() {
        Uri folder = tree();
        if (folder == null) return needsSelection() ? "저장할 폴더를 선택하세요" : "다운로드 / Damda";
        String name = DocumentsContract.getTreeDocumentId(folder);
        if (name.startsWith("primary:")) name = "내장 저장공간 / " + name.substring(8);
        return name;
    }

    void setTree(Uri next) {
        Uri old = tree();
        if (next != null) {
            if (!"content".equals(next.getScheme()) || !DocumentsContract.isTreeUri(next)) {
                throw new IllegalArgumentException("Invalid folder");
            }
            resolver.takePersistableUriPermission(next, ACCESS);
        }
        prefs.edit().putString("tree", next == null ? null : next.toString()).apply();
        if (old != null && !old.equals(next)) {
            try { resolver.releasePersistableUriPermission(old, ACCESS); }
            catch (RuntimeException ignored) { }
        }
    }

    private Uri folderDocument() {
        Uri folder = tree();
        if (folder == null) return DocumentsContract.buildDocumentUri(
                "com.android.externalstorage.documents", "primary:" + DEFAULT_PATH);
        return DocumentsContract.buildDocumentUriUsingTree(folder, DocumentsContract.getTreeDocumentId(folder));
    }

    Intent picker() {
        Intent intent = new Intent(Intent.ACTION_OPEN_DOCUMENT_TREE)
                .addFlags(ACCESS | Intent.FLAG_GRANT_PERSISTABLE_URI_PERMISSION | Intent.FLAG_GRANT_PREFIX_URI_PERMISSION);
        if (tree() != null) intent.putExtra(DocumentsContract.EXTRA_INITIAL_URI, folderDocument());
        return intent;
    }

    Intent viewFolder() {
        Intent open = new Intent(Intent.ACTION_VIEW)
                .setDataAndType(folderDocument(), DocumentsContract.Document.MIME_TYPE_DIR);
        if (tree() != null) open.addFlags(Intent.FLAG_GRANT_READ_URI_PERMISSION);
        return open;
    }

    static final class Saved {
        final Uri uri;
        final String name, mime;
        Saved(Uri uri, String name, String mime) { this.uri = uri; this.name = name; this.mime = mime; }
        Intent view() {
            return new Intent(Intent.ACTION_VIEW).setDataAndType(uri, mime)
                    .addFlags(Intent.FLAG_GRANT_READ_URI_PERMISSION);
        }
    }

    static String mime(String name) throws IOException {
        switch (name.substring(name.lastIndexOf('.')+1)) {
            case "mp4": return "video/mp4";
            case "mkv": return "video/x-matroska";
            case "webm": return "video/webm";
            case "opus": return "audio/opus";
            case "mp3": return "audio/mpeg";
            case "m4a": return "audio/mp4";
            case "flac": return "audio/flac";
            case "wav": return "audio/wav";
            default: throw new IOException("Unsupported extension");
        }
    }

    private String displayName(Uri uri, String original) {
        try (Cursor cursor = resolver.query(uri,new String[]{OpenableColumns.DISPLAY_NAME},null,null,null)) {
            if (cursor!=null && cursor.moveToFirst() && !cursor.isNull(0)) return cursor.getString(0);
        } catch (RuntimeException ignored) { }
        return original;
    }

    // Both APIs create a new document and choose a unique display name on collisions.
    // Keep MediaStore entries hidden until the complete, verified file has been copied.
    Saved publish(File source, AtomicBoolean cancelled) throws IOException {
        if (cancelled.get()) throw new CancellationException();
        String name = source.getName();
        String type = mime(name);
        boolean downloads = tree() == null;
        Uri target;
        if (downloads && Build.VERSION.SDK_INT >= 29) {
            ContentValues values = new ContentValues();
            values.put(MediaStore.MediaColumns.DISPLAY_NAME, name);
            values.put(MediaStore.MediaColumns.MIME_TYPE, type);
            values.put(MediaStore.MediaColumns.RELATIVE_PATH, DEFAULT_PATH + "/");
            values.put(MediaStore.MediaColumns.IS_PENDING, 1);
            target = resolver.insert(MediaStore.Downloads.EXTERNAL_CONTENT_URI, values);
        } else {
            if (downloads) throw new IOException("No selected folder");
            target = DocumentsContract.createDocument(resolver, folderDocument(), type, name);
        }
        if (target == null) throw new IOException("Cannot create file");
        boolean committed = false;
        try {
            try (InputStream in = new FileInputStream(source); OutputStream out = resolver.openOutputStream(target, "w")) {
                if (out == null) throw new IOException("Cannot write");
                copy(in,out,cancelled);
            }
            if (cancelled.get()) throw new CancellationException();
            if (downloads && Build.VERSION.SDK_INT >= 29) {
                ContentValues values = new ContentValues();
                values.put(MediaStore.MediaColumns.IS_PENDING, 0);
                if (resolver.update(target,values,null,null) != 1) throw new IOException("Cannot finish");
            }
            committed = true;
            return new Saved(target, displayName(target,name), type);
        } finally {
            if (!committed) {
                try {
                    if (downloads) resolver.delete(target,null,null);
                    else DocumentsContract.deleteDocument(resolver,target);
                } catch (Exception ignored) { }
            }
        }
    }

    static void copy(InputStream in, OutputStream out, AtomicBoolean cancelled) throws IOException {
        byte[] buf = new byte[256*1024];
        int n;
        while ((n = in.read(buf)) != -1) {
            if (cancelled.get()) throw new CancellationException();
            out.write(buf,0,n);
        }
        out.flush();
    }
}
