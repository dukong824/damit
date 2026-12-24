package kr.damda.android;

import android.content.Intent;
import android.content.Context;
import android.net.Uri;
import android.provider.DocumentsContract;
import android.webkit.WebView;
import android.webkit.WebResourceRequest;
import android.webkit.WebResourceResponse;

import org.junit.Test;
import org.junit.runner.RunWith;
import org.robolectric.Robolectric;
import org.robolectric.RobolectricTestRunner;
import org.robolectric.RuntimeEnvironment;
import org.robolectric.annotation.Config;
import org.robolectric.android.controller.ActivityController;
import org.robolectric.util.ReflectionHelpers;
import java.io.ByteArrayInputStream;
import java.io.ByteArrayOutputStream;
import java.util.Collections;
import java.util.Map;
import java.util.concurrent.CancellationException;
import java.util.concurrent.atomic.AtomicBoolean;
import static org.junit.Assert.*;

@RunWith(RobolectricTestRunner.class)
@Config(sdk=35)
public class AndroidTest {
    @Test public void storageAndFileTypes() throws Exception {
        Context ctx = RuntimeEnvironment.getApplication();
        Storage storage = new Storage(ctx);
        assertEquals("다운로드 / Damda", storage.label());
        assertFalse(storage.needsSelection());
        Intent picker = storage.picker();
        assertEquals(Intent.ACTION_OPEN_DOCUMENT_TREE,picker.getAction());
        assertEquals(Storage.ACCESS,picker.getFlags() & Storage.ACCESS);
        Uri dir = DocumentsContract.buildTreeDocumentUri("com.android.externalstorage.documents","primary:Movies");
        storage.setTree(dir);
        assertTrue(storage.label().endsWith("Movies"));
        assertEquals(dir, new Storage(ctx).tree());
        storage.setTree(null);
        assertNull(storage.tree());
        assertEquals("video/mp4",Storage.mime("test.mp4"));
        assertEquals("audio/mp4",Storage.mime("음악.m4a"));
        assertEquals("video/x-matroska",Storage.mime("a.mkv"));
        assertThrows(java.io.IOException.class,()->Storage.mime("track.part"));
    }

    @Test public void copyAndCancel() throws Exception {
        byte[] source = new byte[400000];
        new java.util.Random(1).nextBytes(source);
        ByteArrayOutputStream out = new ByteArrayOutputStream();
        Storage.copy(new ByteArrayInputStream(source),out,new AtomicBoolean());
        assertArrayEquals(source,out.toByteArray());
        out.reset();
        assertThrows(CancellationException.class,()->Storage.copy(new ByteArrayInputStream(source),out,new AtomicBoolean(true)));
        assertEquals(0,out.size());
    }

    private WebResourceRequest request(String url,boolean main) {
        return new WebResourceRequest() {
            public Uri getUrl(){return Uri.parse(url);}
            public boolean isForMainFrame(){return main;}
            public boolean isRedirect(){return false;}
            public boolean hasGesture(){return false;}
            public String getMethod(){return "GET";}
            public Map<String,String> getRequestHeaders(){return Collections.emptyMap();}
        };
    }

    @Test public void localOnlyBridgeAndShares() throws Exception {
        Intent share = new Intent(Intent.ACTION_SEND).setType("text/plain")
                .putExtra(Intent.EXTRA_TEXT,"https://youtu.be/aaaaaaaaaaa");
        try (ActivityController<MainActivity> c=Robolectric.buildActivity(MainActivity.class,share).setup()) {
            MainActivity host=c.get();
            WebView page=ReflectionHelpers.getField(host,"page");
            assertFalse(page.getSettings().getAllowFileAccess());
            assertFalse(page.getSettings().getAllowContentAccess());
            assertTrue(page.getSettings().getJavaScriptEnabled());
            assertTrue(((java.util.List<?>)ReflectionHelpers.getField(host,"shares")).size()==1);
            host.new Bridge().send("{\"seq\":1,\"op\":\"ready\"}");
            assertTrue(((java.util.List<?>)ReflectionHelpers.getField(host,"shares")).isEmpty());
            MainActivity.LocalContent client=host.new LocalContent();
            String local="https://appassets.androidplatform.net/";
            for(String name:new String[]{"index.html","ui.js","style.css","media.svg","android.js","PretendardVariable.woff2"}) {
                WebResourceResponse response = client.shouldInterceptRequest(page,request(local+name,name.equals("index.html")));
                assertEquals(200,response.getStatusCode());
                assertTrue(response.getData().read()!=-1);
                response.getData().close();
            }
            for (String url:new String[]{local+"../yt-dlp","file:///etc/hosts","https://example.com/ui.js","https://i.ytimg.com/other.jpg"})
                assertEquals(403,client.shouldInterceptRequest(page,request(url,false)).getStatusCode());
            String poster="https://i.ytimg.com/vi/aaaaaaaaaaa/mqdefault.jpg";
            assertNull(client.shouldInterceptRequest(page,request(poster,false)));
            assertEquals(403,client.shouldInterceptRequest(page,request(poster,true)).getStatusCode());
        }
    }
}
