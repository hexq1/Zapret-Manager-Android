package org.zapret.platform;

import android.content.Context;
import android.content.pm.ApplicationInfo;
import android.content.pm.PackageInfo;
import android.content.pm.PackageManager;
import android.graphics.Bitmap;
import android.graphics.Canvas;
import android.graphics.drawable.Drawable;
import android.os.Process;
import android.os.UserHandle;
import android.util.LruCache;
import android.webkit.WebResourceResponse;
import java.io.ByteArrayInputStream;
import java.io.ByteArrayOutputStream;
import java.io.IOException;
import java.util.Collections;
import org.json.JSONArray;
import org.json.JSONObject;

/** Enrich the package's eligible pairs without querying any other profile. */
final class OwnerApplications {
    private final Context context;
    private final LruCache<String,byte[]> icons = new LruCache<>(96);

    OwnerApplications(Context context) { this.context = context; }

    private PackageInfo resolve(String name, int uid) throws Exception {
        if (!Process.myUserHandle().equals(UserHandle.getUserHandleForUid(0))
                || uid < 10000 || uid > 19999 || name.equals(context.getPackageName())
                || !name.matches("[a-zA-Z0-9_.]+")) throw new IOException("Недоступный профиль или UID");
        PackageManager pm = context.getPackageManager();
        PackageInfo info = pm.getPackageInfo(name, 0);
        String[] owners = pm.getPackagesForUid(uid);
        if (info.applicationInfo == null || info.applicationInfo.uid != uid || owners == null
                || owners.length != 1 || !name.equals(owners[0]))
            throw new IOException("Изменился владелец UID");
        return info;
    }

    JSONArray describe(JSONArray pairs) throws Exception {
        if (pairs.length() > 10000) throw new IOException("Слишком много приложений");
        JSONArray records = new JSONArray();
        for (int i = 0; i < pairs.length(); i++) {
            JSONObject pair = pairs.getJSONObject(i);
            String name = pair.getString("package");
            int uid = pair.getInt("uid");
            PackageInfo info = resolve(name, uid);
            ApplicationInfo app = info.applicationInfo;
            String label = app.loadLabel(context.getPackageManager()).toString()
                    .replaceAll("[\\p{Cc}\\p{Cf}]", "").trim();
            records.put(new JSONObject().put("package", name).put("uid", uid)
                    .put("title", label.isEmpty() ? name : label.substring(0, Math.min(128,label.length())))
                    .put("system", (app.flags & (ApplicationInfo.FLAG_SYSTEM |
                            ApplicationInfo.FLAG_UPDATED_SYSTEM_APP)) != 0)
                    .put("version", info.lastUpdateTime));
        }
        return records;
    }

    WebResourceResponse icon(String path) throws Exception {
        String[] parts = path.split("/");
        PackageInfo info = resolve(parts[3], Integer.parseInt(parts[1]));
        if (info.lastUpdateTime != Long.parseLong(parts[2])) throw new IOException("Приложение обновлено");
        byte[] png = icons.get(path);
        if (png == null) {
            Drawable drawable = info.applicationInfo.loadIcon(context.getPackageManager());
            Bitmap pixels = Bitmap.createBitmap(96, 96, Bitmap.Config.ARGB_8888);
            drawable.setBounds(0, 0, 96, 96);
            drawable.draw(new Canvas(pixels));
            ByteArrayOutputStream out = new ByteArrayOutputStream();
            pixels.compress(Bitmap.CompressFormat.PNG, 100, out);
            png = out.toByteArray();
            icons.put(path, png);
        }
        return new WebResourceResponse("image/png", null, 200, "OK",
                Collections.singletonMap("Cache-Control", "no-store"), new ByteArrayInputStream(png));
    }
}
