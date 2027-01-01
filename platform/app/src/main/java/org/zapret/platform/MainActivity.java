package org.zapret.platform;

import android.app.*;
import android.content.Intent;
import android.graphics.Insets;
import android.net.Uri;
import android.os.Bundle;
import android.view.*;
import android.webkit.*;
import android.widget.*;
import org.json.*;
import java.io.*;
import java.net.URL;
import java.nio.charset.StandardCharsets;
import java.nio.file.Files;
import java.util.*;
import java.util.concurrent.*;
import javax.net.ssl.HttpsURLConnection;

public final class MainActivity extends Activity {
    private static final String ORIGIN = "https://manager.android.local/";
    // APatch stages the first installation until boot. Only use that path when there is no active backend.
    private static final String COMMAND =
        "for d in /data/adb/modules/zm-platform /data/adb/modules_update/zm-platform; do " +
        "[ ! -e $d/disable ] && [ ! -e $d/remove ] || exit 2; " +
        "if [ -x $d/bin/zm-platform ]; then exec $d/bin/zm-platform; fi; done; exit 127";
    private final ExecutorService worker = Executors.newSingleThreadExecutor();
    private WebView web;
    private final OwnerApplications applications = new OwnerApplications(this);
    private int picking;
    private static final int INSTALL=11, EXPORT=12, IMPORT=13, REPORT=14;
    private String report;

    public void onCreate(Bundle state) {
        super.onCreate(state);
        FrameLayout frame = new FrameLayout(this);
        frame.setOnApplyWindowInsetsListener((v,i)->{
            Insets a=i.getInsets(WindowInsets.Type.systemBars()|WindowInsets.Type.displayCutout()|WindowInsets.Type.ime());
            v.setPadding(a.left,a.top,a.right,a.bottom);
            return WindowInsets.CONSUMED;
        });
        web=new WebView(this);
        WebView.setWebContentsDebuggingEnabled(false);
        frame.addView(web);
        getWindow().getInsetsController().setSystemBarsAppearance(
            WindowInsetsController.APPEARANCE_LIGHT_STATUS_BARS|WindowInsetsController.APPEARANCE_LIGHT_NAVIGATION_BARS,
            WindowInsetsController.APPEARANCE_LIGHT_STATUS_BARS|WindowInsetsController.APPEARANCE_LIGHT_NAVIGATION_BARS);
        setContentView(frame);
        WebSettings settings=web.getSettings();
        settings.setJavaScriptEnabled(true);
        settings.setDomStorageEnabled(true);
        settings.setAllowFileAccess(false);
        settings.setAllowContentAccess(false);
        settings.setMixedContentMode(WebSettings.MIXED_CONTENT_NEVER_ALLOW);
        web.setWebViewClient(new WebViewClient(){
            public boolean shouldOverrideUrlLoading(WebView w,WebResourceRequest r){
                return !r.getUrl().toString().startsWith(ORIGIN+"index.html#");
            }
            public WebResourceResponse shouldInterceptRequest(WebView w,WebResourceRequest r){
                String u=r.getUrl().toString();
                if (u.startsWith(ORIGIN)&&r.getMethod().equals("GET")) {
                    String path=u.substring(ORIGIN.length());
                    if(path.matches("icon/1[0-9]{4}/[0-9]+/[a-zA-Z0-9_.]+")) try {
                        return applications.icon(path);
                    }catch(Exception ignored){return new WebResourceResponse("image/png",null,null);}
                    if(path.matches("page/[a-z][a-z0-9_-]{0,47}/[0-9a-f]{64}/[0-9]{1,5}[.]js")) try {
                        String[] parts=path.split("/");
                        JSONObject q=new JSONObject().put("Op","page").put("ID",parts[1])
                            .put("Hash",parts[2]).put("Page",Integer.parseInt(parts[3].split("[.]")[0]));
                        byte[] body=((String)root(q)).getBytes(StandardCharsets.UTF_8);
                        return new WebResourceResponse("application/javascript","UTF-8",200,"OK",
                            Collections.singletonMap("Cache-Control","no-store"),new ByteArrayInputStream(body));
                    }catch(Exception e){android.util.Log.e("ZMPlatform","Package page",e);}
                    if(path.matches("[a-z]+[.](html|js|css|txt)")) try {
                        String type=path.endsWith(".js")?"application/javascript":"text/"+path.substring(path.indexOf('.')+1);
                        return new WebResourceResponse(type,"UTF-8",getAssets().open(path));
                    }catch(IOException ignored){}
                }
                return new WebResourceResponse("text/plain","UTF-8",null);
            }
        });
        web.setWebChromeClient(new WebChromeClient(){
            public boolean onConsoleMessage(ConsoleMessage msg){
                if(msg.messageLevel()==ConsoleMessage.MessageLevel.ERROR)
                    android.util.Log.e("ZMPlatform",msg.sourceId()+" "+msg.lineNumber()+" "+msg.message());
                return true;
            }
        });
        web.addJavascriptInterface(new Bridge(),"ManagerRpc");
        web.loadUrl(ORIGIN+"index.html");
    }
    public void onBackPressed(){
        web.evaluateJavascript("window.backPanel && backPanel()",v->{if(!"true".equals(v))finish();});
    }
    protected void onDestroy(){
        worker.shutdownNow();
        web.removeJavascriptInterface("ManagerRpc");
        web.destroy();
        super.onDestroy();
    }
    private void js(String script){
        runOnUiThread(()->{if(!isDestroyed())web.evaluateJavascript(script,null);});
    }
    private void progress(String s){js("progress("+JSONObject.quote(s)+")");}
    private interface Task {Object run() throws Exception;}
    private void submit(int n, Task task){
        worker.execute(()->{
            try {
                Object result=task.run();
                String payload=new JSONObject().put("result",result).toString();
                js("reply("+n+",JSON.parse("+JSONObject.quote(payload)+"))");
            }catch(Exception e){
                js("reply("+n+",{error:"+JSONObject.quote(e.toString())+"})");
            }
        });
    }
    private static long copy(InputStream in,OutputStream out,long limit) throws IOException{
        byte[] buf=new byte[32768];long count=0;
        for(int len;(len=in.read(buf))!=-1;){
            count+=len;
            if(count>limit)throw new IOException("Превышен размер файла");
            out.write(buf,0,len);
        }
        return count;
    }
    private static String text(InputStream in,long limit)throws IOException{
        ByteArrayOutputStream out=new ByteArrayOutputStream();
        try(in){copy(in,out,limit);}
        return out.toString("UTF-8");
    }
    private Object root(JSONObject q,List<File> files)throws Exception{
        Process process=new ProcessBuilder("su","-c",COMMAND).redirectErrorStream(true).start();
        try{
            try(OutputStream out=process.getOutputStream()){
                out.write((q+"\n").getBytes(StandardCharsets.UTF_8));
                for(File file:files)Files.copy(file.toPath(),out);
            }
            String body=text(process.getInputStream(),8<<20).trim();
            int exit=process.waitFor();
            if(!body.startsWith("{"))throw new IOException("APatch · проверьте root и модуль ("+exit+") "+body);
            JSONObject response=new JSONObject(body);
            if(response.has("error"))throw new IOException(response.getString("error"));
            if(exit!=0)throw new IOException("APatch exit "+exit);
            return response.get("result");
        }finally{process.destroy();}
    }
    private Object root(JSONObject q)throws Exception{return root(q,Collections.emptyList());}
    private static HttpsURLConnection open(String address)throws Exception{
        URL url=new URL(address);
        for(int hop=0;hop<6;hop++){
            if(!"https".equals(url.getProtocol())||url.getUserInfo()!=null||url.getRef()!=null)
                throw new IOException("Требуется HTTPS без данных входа");
            HttpsURLConnection c=(HttpsURLConnection)url.openConnection();
            c.setInstanceFollowRedirects(false);c.setConnectTimeout(12000);c.setReadTimeout(30000);
            final int code;
            try{code=c.getResponseCode();}catch(Exception e){c.disconnect();throw e;}
            if(code==200)return c;
            String location=c.getHeaderField("Location");c.disconnect();
            if((code==301||code==302||code==303||code==307||code==308)&&location!=null){url=new URL(url,location);continue;}
            throw new IOException("HTTP "+code);
        }
        throw new IOException("Слишком много перенаправлений HTTPS");
    }
    private Object signedCatalog(String address)throws Exception{
        String body;
        try{
            HttpsURLConnection net=open(address);
            try{body=text(net.getInputStream(),512<<10);}finally{net.disconnect();}
        }catch(IOException offline){
            try{return root(new JSONObject().put("Op","catalog_cached").put("URL",address));}
            catch(Exception missing){throw new IOException("Каталог недоступен: "+offline.getMessage()+". "+missing.getMessage());}
        }
        // Signature failures do not silently fall back to a cached document.
        return root(new JSONObject().put("Op","catalog_verify").put("URL",address).put("Text",body));
    }
    private Object trustCatalog(JSONObject q)throws Exception{
        final String address=q.getString("URL"),key=q.getString("Text"),channel=q.getString("Mode");
        if(!key.matches("[0-9a-f]{64}"))throw new IOException("Требуется открытый ключ Ed25519 из 64 hex-символов");
        CompletableFuture<Boolean> answer=new CompletableFuture<>();
        runOnUiThread(()->new AlertDialog.Builder(this).setTitle("Доверять каталогу?")
            .setMessage(address+"\nКанал: "+channel+"\nОткрытый ключ Ed25519\n"+key+"\nСверьте ключ с независимым источником.")
            .setPositiveButton("Доверять",(d,b)->answer.complete(true))
            .setNegativeButton("Отмена",(d,b)->answer.complete(false)).setOnCancelListener(d->answer.complete(false)).show());
        if(!answer.get())throw new IOException("Добавление источника отменено");
        return root(new JSONObject().put("Op","catalog_trust").put("URL",address).put("Text",key).put("Mode",channel));
    }
    private static String fileSHA(File f)throws Exception{
        java.security.MessageDigest d=java.security.MessageDigest.getInstance("SHA-256");
        try(InputStream in=new FileInputStream(f)){byte[] b=new byte[65536];int n;while((n=in.read(b))!=-1)d.update(b,0,n);}
        StringBuilder out=new StringBuilder();for(byte b:d.digest())out.append(String.format(Locale.ROOT,"%02x",b&255));return out.toString();
    }
    private Object install(List<Uri> uris,JSONArray remote)throws Exception{
        List<File> files=new ArrayList<>();
        JSONArray entries=new JSONArray();
        try{
            int count=remote==null?uris.size():remote.length();
            if(count<1||count>16)throw new IOException("Выберите от 1 до 16 пакетов");
            long left=256L<<20;
            for(int i=0;i<count;i++){
                progress("Чтение ZIP · "+(i+1)+" / "+count);
                File f=File.createTempFile("package-",".zip",getCacheDir());
                files.add(f);
                JSONObject a=new JSONObject();
                HttpsURLConnection net=null;
                try(OutputStream out=new FileOutputStream(f)){
                    if(remote!=null){
                        JSONObject item=remote.getJSONObject(i);
                        String sha=item.getString("SHA256");
                        if(!sha.matches("[0-9a-f]{64}")||item.getInt("Revision")<1||item.getString("ID").isEmpty())
                            throw new IOException("Некорректная запись каталога");
                        a.put("SHA256",sha).put("ID",item.getString("ID")).put("Revision",item.getInt("Revision"));
                        File saved=new File(getFilesDir(),"package-cache/"+sha+".zip");
                        if(saved.isFile()&&saved.length()<=(128L<<20)&&sha.equals(fileSHA(saved))){
                            left-=saved.length();if(left<0)throw new IOException("Превышен размер пакетов");
                            Files.copy(saved.toPath(),out);entries.put(a.put("Size",saved.length()));continue;
                        }
                        net=open(item.getString("URL"));
                    }
                    try(InputStream in=net==null?getContentResolver().openInputStream(uris.get(i)):net.getInputStream()){
                        left-=copy(in,out,Math.min(left,128L<<20));
                    }
                }finally{if(net!=null)net.disconnect();}
                entries.put(a.put("Size",f.length()));
            }
            progress("Проверка подписей, совместимости и SHA-256");
            JSONObject request=new JSONObject().put("Op","inspect").put("Archives",entries);
            JSONArray checked=(JSONArray)root(request,files);
            JSONObject approved=new JSONObject();
            StringBuilder details=new StringBuilder("Пакеты смогут выполнять код с правами root и добавлять скрипты в интерфейс. Сверьте ключи издателей с доверенным источником.\n");
            for(int i=0;i<count;i++){
                JSONObject p=checked.getJSONObject(i);
                String hash=p.getString("SHA256"), key=p.getString("Publisher");
                entries.getJSONObject(i).put("SHA256",hash).put("ID",p.getString("ID"));
                approved.put(hash,key);
                if(remote!=null){
                    File cache=new File(getFilesDir(),"package-cache");if(!cache.isDirectory()&&!cache.mkdirs())throw new IOException("Не удалось создать кеш пакетов");
                    File saved=new File(cache,hash+".zip");
                    if(!saved.isFile()||!hash.equals(fileSHA(saved))){File next=File.createTempFile("verified-",".next",cache);
                        try{Files.copy(files.get(i).toPath(),next.toPath(),java.nio.file.StandardCopyOption.REPLACE_EXISTING);
                            if(!next.renameTo(saved))throw new IOException("Не удалось сохранить проверенный ZIP");
                        }finally{next.delete();}}
                }
                details.append("\n").append(p.optString("Name",p.getString("ID"))).append(" (").append(p.getString("ID")).append(") · ").append(p.getInt("Revision"))
                    .append("\nEd25519\n").append(key).append("\n");
            }
            CompletableFuture<Boolean> answer=new CompletableFuture<>();
            runOnUiThread(()->{
                if(isDestroyed()){answer.complete(false);return;}
                new AlertDialog.Builder(this).setTitle("Установить пакеты?").setMessage(details)
                    .setPositiveButton("Установить",(d,b)->answer.complete(true))
                    .setNegativeButton("Отмена",(d,b)->answer.complete(false))
                    .setOnCancelListener(d->answer.complete(false)).show();
            });
            if(!answer.get())throw new IOException("Установка отменена");
            progress("Установка и регистрация страниц");
            return root(request.put("Op","install").put("Approve",approved),files);
        }finally{for(File file:files)file.delete();}
    }
    // Never let a page choose an arbitrary Intent, destination, or secret.
    // Re-fetch the running adapter's signed RPC on every tap.
    private boolean openTelegram(JSONObject request) throws IOException {
        final Uri target;
        try {
            String hash=request.getString("Hash");
            if(!hash.matches("[0-9a-f]{64}"))throw new IllegalArgumentException();
            JSONObject q=new JSONObject().put("Op","rpc").put("ID","tgws")
                .put("Hash",hash).put("Method","links");
            JSONObject live=new JSONObject((String)root(q));
            if(!live.optBoolean("running"))throw new IllegalArgumentException();
            String protocol=request.getString("Protocol");
            if("mt".equals(protocol)){
                Uri link=Uri.parse(live.getString("mt"));
                if(!"tg".equals(link.getScheme())||!"proxy".equals(link.getEncodedAuthority())
                    ||!link.getPath().isEmpty()||link.getFragment()!=null
                    ||!link.getQueryParameterNames().equals(new HashSet<>(Arrays.asList("server","port","secret"))))
                    throw new IllegalArgumentException();
                for(String key:link.getQueryParameterNames())
                    if(link.getQueryParameters(key).size()!=1)throw new IllegalArgumentException();
                if(!"127.0.0.1".equals(link.getQueryParameter("server"))
                    ||!link.getQueryParameter("secret").matches("[a-fA-F0-9]{32,512}"))throw new IllegalArgumentException();
                target=link;
            }else if("socks".equals(protocol)){
                Uri endpoint=Uri.parse(live.getString("socks"));
                if(!"socks5".equals(endpoint.getScheme())||!"127.0.0.1".equals(endpoint.getHost())
                    ||endpoint.getUserInfo()!=null)throw new IllegalArgumentException();
                target=new Uri.Builder().scheme("tg").authority("socks")
                    .appendQueryParameter("server","127.0.0.1")
                    .appendQueryParameter("port",Integer.toString(endpoint.getPort())).build();
            }else throw new IllegalArgumentException();
            int port=Integer.parseInt(target.getQueryParameter("port"));
            if(port<1||port>65535)throw new IllegalArgumentException();
        }catch(Exception invalid){
            throw new IOException("Запустите Telegram WS Proxy и обновите страницу.");
        }
        // Only installed Telegram clients of this profile. No generic chooser,
        // implicit browser, cross-profile fallback or URI in exception logs.
        for(String pkg:Arrays.asList("org.telegram.messenger","org.telegram.messenger.web",
                "com.radolyn.ayugram","org.thunderdog.challegram")){
            Intent intent=new Intent(Intent.ACTION_VIEW,target).setPackage(pkg);
            if(intent.resolveActivity(getPackageManager())==null)continue;
            CompletableFuture<Boolean> opened=new CompletableFuture<>();
            runOnUiThread(()->{
                try{
                    if(isDestroyed()||!hasWindowFocus()){opened.complete(false);return;}
                    startActivity(intent);
                    opened.complete(true);
                }catch(RuntimeException ignored){opened.complete(false);}
            });
            try{if(opened.get(5,TimeUnit.SECONDS))return true;}catch(Exception ignored){}
            throw new IOException("Не удалось открыть Telegram.");
        }
        throw new IOException("Поддерживаемый клиент Telegram не найден в этом профиле.");
    }
    private final class Bridge {
        @JavascriptInterface public void applications(int n, String pairs){
            submit(n,()->applications.describe(new JSONArray(pairs)));
        }
        @JavascriptInterface public void call(int n,String json){
            submit(n,()->{
                JSONObject q=new JSONObject(json);
                switch(q.getString("Op")){
                    case "telegram":return openTelegram(q);
                    case "catalog":return signedCatalog(q.getString("URL"));
                    case "catalog_trust":return trustCatalog(q);
                    case "remote":
                        JSONArray plan=(JSONArray)root(new JSONObject().put("Op","catalog_plan").put("URL",q.getString("Source"))
                            .put("Text",q.getJSONArray("Items").toString()));
                        return install(null,plan);
                    case "about":return text(getAssets().open("notice.txt"),32768);
                    case "capabilities":case "activity":case "snapshot":case "start":case "stop":case "restart":case "switch":
                    case "remove":case "rollback":case "diagnose":case "configure":
                    case "rpc":case "automation":case "lists":case "library":case "tether":return root(q);
                    default:throw new IOException("RPC denied");
                }
            });
        }
        @JavascriptInterface public void saveText(int n,String content){
            runOnUiThread(()->{
                if(report!=null||content.length()>1048576){js("reply("+n+",{error:'Экспорт занят или файл слишком большой'})");return;}
                picking=n;
                report=content;
                Intent i=new Intent(Intent.ACTION_CREATE_DOCUMENT).addCategory(Intent.CATEGORY_OPENABLE)
                    .setType("text/plain").putExtra(Intent.EXTRA_TITLE,"results.txt");
                startActivityForResult(i,REPORT);
            });
        }
        @JavascriptInterface public void choose(int n,int code){
            if(code<INSTALL||code>IMPORT)return;
            runOnUiThread(()->{
                picking=n;
                Intent i=new Intent(code==EXPORT?Intent.ACTION_CREATE_DOCUMENT:Intent.ACTION_OPEN_DOCUMENT);
                i.addCategory(Intent.CATEGORY_OPENABLE);
                i.setType(code==EXPORT?"application/json":"*/*");
                if(code==EXPORT)i.putExtra(Intent.EXTRA_TITLE,"zm-settings.json");
                if(code==INSTALL)i.putExtra(Intent.EXTRA_ALLOW_MULTIPLE,true);
                startActivityForResult(i,code);
            });
        }
    }
    protected void onActivityResult(int code,int result,Intent data){
        super.onActivityResult(code,result,data);
        String export=report;
        if(code==REPORT)report=null;
        submit(picking,()->{
            if(result!=RESULT_OK||data==null)throw new IOException("Выбор отменён");
            Uri uri=data.getData();
            if(code==INSTALL){
                List<Uri> files=new ArrayList<>();
                if(data.getClipData()!=null){
                    for(int i=0;i<data.getClipData().getItemCount();i++)files.add(data.getClipData().getItemAt(i).getUri());
                }else files.add(uri);
                return install(files,null);
            }
            if(code==REPORT){
                if(export==null)throw new IOException("Повторите экспорт");
                try(OutputStream out=getContentResolver().openOutputStream(uri,"wt")){
                    out.write(export.getBytes(StandardCharsets.UTF_8));
                }
                return true;
            }
            if(code==EXPORT){
                Object backup=root(new JSONObject().put("Op","backup"));
                try(OutputStream out=getContentResolver().openOutputStream(uri,"wt")){
                    out.write(backup.toString().getBytes(StandardCharsets.UTF_8));
                }
                return true;
            }
            String content=text(getContentResolver().openInputStream(uri),900000);
            return root(new JSONObject().put("Op","restore").put("Backup",new JSONObject(content)));
        });
    }
}
