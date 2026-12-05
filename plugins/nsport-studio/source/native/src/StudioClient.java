// SPDX-License-Identifier: GPL-3.0-only
package bench.hmidemo;
import java.io.*;
import java.net.*;
import java.nio.charset.StandardCharsets;
import java.util.*;

/** Bounded loopback-only bridge. Never opens ALSA or writes factory vehicle data. */
final class StudioClient {
    static final String SETTINGS="/api/v1/plugins/nsport-studio/settings";
    private final int hostPort, statusPort;
    StudioClient(){this(8080,18765);}
    StudioClient(int h,int s){hostPort=h;statusPort=s;}
    static final class Snapshot {
        final boolean valid, playing, road, parked, explicitlyStopped;
        final double speed,rpm,synthRPM; final int gear,seconds; final String pcm,preset,state,message,ignitionPhase;
        final Map<String,Object> values; final Object revision;
        Snapshot(Map<String,Object> s, Map<String,Object> v, Object rev, double transportMs){
            Map<String,Object>d=object(s.get("data"));
            speed=num(d.get("speed_kph"));rpm=num(d.get("target_rpm"));gear=(int)num(d.get("virtual_gear"));
            valid=Boolean.TRUE.equals(d.get("valid"))&&num(d.get("sample_age_ms"))>=0&&num(d.get("sample_age_ms"))+transportMs<=450&&speed>=0&&speed<=250&&rpm>=0&&rpm<=10000;
            explicitlyStopped=Boolean.FALSE.equals(s.get("playing"))&&Boolean.FALSE.equals(s.get("roadtest"));
            parked=valid&&speed==0; playing=Boolean.TRUE.equals(s.get("playing"));road=Boolean.TRUE.equals(s.get("roadtest"));seconds=(int)num(s.get("seconds"));
            double sr=num(d.get("synth_rpm"));synthRPM=Double.isFinite(sr)&&sr>=0&&sr<=10000?sr:Double.NaN;ignitionPhase=str(d.get("ignition_phase"));
            pcm=str(s.get("pcm"));preset=str(s.get("preset"));state=str(s.get("state"));message=str(s.get("message"));values=v;revision=rev;
        }
    }
    Snapshot read() throws IOException {
        Map<String,Object> q=get(hostPort,SETTINGS);
        long before=System.nanoTime();
        Map<String,Object> s=get(statusPort,"/status");
        return new Snapshot(s,object(q.get("values")),q.get("revision"),(System.nanoTime()-before)/1000000.0);
    }
    boolean stationaryIdle() throws IOException {Snapshot s=read();return s.parked&&s.explicitlyStopped&&Boolean.FALSE.equals(s.values.get("roadtest"))&&Boolean.FALSE.equals(s.values.get("preview"));}
    void set(String key,int value) throws IOException {
        boolean allowed=("preset".equals(key)&&value>=0&&value<=4)||("style".equals(key)&&value>=0&&value<=2)||("gain".equals(key)&&value>=1&&value<=35)||("duration".equals(key)&&(value==90||value==180||value==300||value==600||value==0))||("boost".equals(key)&&value>=-50&&value<=50);
        if(!allowed)throw new IOException("Invalid native setting");
        Snapshot s=read();
        if(!s.parked)throw new IOException("Parked fresh speed required");
        patch(Collections.<String,Object>singletonMap(key,value),s.values,s.revision);
    }
    void saveDraft(Map<String,Object> edits,Object expectedRevision) throws IOException {
        if(edits.isEmpty())return;
        for(Map.Entry<String,Object> e:edits.entrySet()) {
            int v=integer(edits,e.getKey(),Integer.MIN_VALUE);
            if(num(e.getValue())!=v||!PanelState.allowed(e.getKey(),v))throw new IOException("Invalid native setting: "+e.getKey());
        }
        Snapshot s=read();
        if(!s.parked||s.playing||!Boolean.FALSE.equals(s.values.get("roadtest"))||!Boolean.FALSE.equals(s.values.get("preview")))throw new IOException("Parked stopped session required");
        if(!Objects.equals(expectedRevision,s.revision))throw new IOException("Configuration changed; reload first");
        patch(edits,s.values,s.revision);
    }
    static int safeGain(Map<String,Object> values) {
        double gain=num(values.get("gain")),boost=num(values.get("boost"));
        if(!Double.isFinite(gain)||gain!=Math.floor(gain)||gain<1||gain>70||!Double.isFinite(boost)||boost!=Math.floor(boost)||boost< -50||boost>50)return -1;
        return Math.min((int)gain,Math.min(35,(int)Math.floor(3500.0/(100+boost))));
    }
    static boolean requested(Snapshot s){return Boolean.TRUE.equals(s.values.get("roadtest"))||Boolean.TRUE.equals(s.values.get("preview"));}
    static String startBlock(Snapshot s){
        if(!s.valid)return "车速数据不可用";
        if(!s.parked)return "车辆移动中";
        if(s.playing)return "音效尚未结束";
        if(!"closed".equals(s.pcm))return "声卡占用";
        if(!Boolean.FALSE.equals(s.values.get("preview"))||!Boolean.FALSE.equals(s.values.get("roadtest")))return "已有播放请求";
        if(safeGain(s.values)<1)return "音量配置无效";
        return "";
    }
    void start(boolean preview) throws IOException { startChecked(preview,false,null); }
    // The one-touch button explicitly shows the reduced gain BEFORE the user presses it.
    // Revision check prevents reducing a newly changed configuration behind the user's back.
    void startAtSafeGain(boolean preview,Object expectedRevision) throws IOException {startChecked(preview,true,expectedRevision);}
    private void startChecked(boolean preview,boolean allowReduction,Object expectedRevision)throws IOException{
        Snapshot s=read();String blocked=startBlock(s);if(!blocked.isEmpty())throw new IOException(blocked);
        if(allowReduction&&!Objects.equals(expectedRevision,s.revision))throw new IOException("配置已更新，请重试");
        int gain=safeGain(s.values);int original=integer(s.values,"gain",-1);
        if(!allowReduction&&gain!=original)throw new IOException("Native candidate gain must be 1–35%");
        Map<String,Object> v=new LinkedHashMap<>();if(gain!=original)v.put("gain",gain);v.put("preview",preview);v.put("roadtest",!preview);patch(v,s.values,s.revision);
    }
    void stop() throws IOException {Map<String,Object> v=new LinkedHashMap<>();v.put("preview",false);v.put("roadtest",false);Map<String,Object> q=get(hostPort,SETTINGS);patch(v,object(q.get("values")),q.get("revision"));}
    private void patch(Map<String,Object> changes,Map<String,Object> values,Object revision) throws IOException {
        if(!(revision instanceof String||revision instanceof Number))throw new IOException("Missing settings revision");
        for(String k:changes.keySet())if(!values.containsKey(k))throw new IOException("Missing setting: "+k);
        Map<String,Object> body=new LinkedHashMap<>();body.put("revision",revision);body.put("values",changes);
        request(hostPort,"PATCH",SETTINGS,Json.encode(body));
        Map<String,Object> saved=object(get(hostPort,SETTINGS).get("values"));
        for(String k:changes.keySet()){Object v=changes.get(k),a=saved.get(k);if(v instanceof Number&&a instanceof Number){if(num(v)!=num(a))throw new IOException("Readback differs: "+k);}else if(!Objects.equals(v,a))throw new IOException("Readback differs: "+k);}
    }
    private Map<String,Object> get(int p,String path)throws IOException{return object(Json.parse(request(p,"GET",path,null)));}
    /** Java 8 HttpURLConnection rejects PATCH; explicit HTTP/1.1 local transport with bounded chunk parsing. */
    private String request(int port,String method,String path,String body)throws IOException {
        byte[] bytes=body==null?new byte[0]:body.getBytes(StandardCharsets.UTF_8);
        try(Socket socket=new Socket()){
            socket.connect(new InetSocketAddress("127.0.0.1",port),500);socket.setSoTimeout(800);
            OutputStream out=socket.getOutputStream();String header=method+" "+path+" HTTP/1.1\r\nHost: 127.0.0.1:"+port+"\r\nConnection: close\r\nAccept: application/json\r\n"+(body==null?"":"Content-Type: application/json\r\nContent-Length: "+bytes.length+"\r\n")+"\r\n";
            out.write(header.getBytes(StandardCharsets.US_ASCII));out.write(bytes);out.flush();
            InputStream in=new BufferedInputStream(socket.getInputStream());String status=line(in);String[] bits=status.split(" ",3);if(bits.length<2||!bits[1].matches("[0-9]{3}"))throw new IOException("Bad HTTP status");int code=Integer.parseInt(bits[1]);Map<String,String> headers=new HashMap<>();
            for(int i=0;i<64;i++){String h=line(in);if(h.isEmpty())break;int k=h.indexOf(':');if(k<=0||i==63)throw new IOException("Bad HTTP headers");headers.put(h.substring(0,k).toLowerCase(Locale.ROOT),h.substring(k+1).trim());}
            if(code<200||code>=300)throw new IOException("Host HTTP "+code);if(code==204)return "";
            ByteArrayOutputStream result=new ByteArrayOutputStream();
            if("chunked".equalsIgnoreCase(headers.get("transfer-encoding"))){for(int i=0;i<8192;i++){String h=line(in).split(";",2)[0];int n;try{n=Integer.parseInt(h,16);}catch(NumberFormatException e){throw new IOException("Bad chunk",e);}if(n==0)break;readN(in,result,n);if(!line(in).isEmpty())throw new IOException("Bad chunk ending");if(i==8191)throw new IOException("Too many chunks");}}
            else if(headers.containsKey("content-length")){int n;try{n=Integer.parseInt(headers.get("content-length"));}catch(NumberFormatException e){throw new IOException("Bad length",e);}readN(in,result,n);}
            else {byte[] b=new byte[4096];for(int n;(n=in.read(b))!=-1;){if(result.size()+n>65536)throw new IOException("Response too large");result.write(b,0,n);}}
            return new String(result.toByteArray(),StandardCharsets.UTF_8);
        }
    }
    private static void readN(InputStream in,ByteArrayOutputStream out,int n)throws IOException{if(n<0||n>65536-out.size())throw new IOException("Response too large");byte[] b=new byte[4096];while(n>0){int k=in.read(b,0,Math.min(n,b.length));if(k<0)throw new EOFException();out.write(b,0,k);n-=k;}}
    private static String line(InputStream in)throws IOException{ByteArrayOutputStream b=new ByteArrayOutputStream();for(int i=0;i<8192;i++){int c=in.read();if(c<0)throw new EOFException();if(c==10){byte[] a=b.toByteArray();if(a.length==0||a[a.length-1]!=13)throw new IOException("Bad HTTP line");return new String(a,0,a.length-1,StandardCharsets.US_ASCII);}b.write(c);}throw new IOException("Header too large");}
    @SuppressWarnings("unchecked") static Map<String,Object> object(Object o){if(!(o instanceof Map))throw new IllegalArgumentException("Expected JSON object");return (Map<String,Object>)o;}
    static double num(Object n){return n instanceof Number?((Number)n).doubleValue():Double.NaN;}
    static String str(Object v){return v instanceof String?(String)v:"";}
    static int integer(Map<String,Object> m,String k,int fallback){Object x=m.get(k);return x instanceof Number?((Number)x).intValue():fallback;}
    /** Strict small JSON codec for JRE8 without vendor or third-party JSON dependencies. */
    static final class Json {
        final String s;int i;Json(String s){this.s=s;}
        static Object parse(String s){Json p=new Json(s);Object v=p.value(0);p.ws();if(p.i!=s.length())throw new IllegalArgumentException("Trailing JSON");return v;}
        void ws(){while(i<s.length()&&Character.isWhitespace(s.charAt(i)))i++;}
        boolean eat(char c){ws();if(i<s.length()&&s.charAt(i)==c){i++;return true;}return false;}
        void need(char c){if(!eat(c))throw new IllegalArgumentException("JSON expected "+c);}
        Object value(int depth){if(depth>24)throw new IllegalArgumentException("JSON depth");ws();if(i>=s.length())throw new IllegalArgumentException("EOF JSON");char c=s.charAt(i);if(c=='"')return string();if(c=='{'){i++;Map<String,Object> m=new LinkedHashMap<>();if(eat('}'))return m;do{ws();String k=string();need(':');if(m.containsKey(k))throw new IllegalArgumentException("Duplicate key");m.put(k,value(depth+1));}while(eat(','));need('}');return m;}if(c=='['){i++;List<Object>a=new ArrayList<>();if(eat(']'))return a;do{a.add(value(depth+1));}while(eat(','));need(']');return a;}
            for(String t:new String[]{"true","false","null"})if(s.startsWith(t,i)){i+=t.length();return t.equals("null")?null:Boolean.valueOf(t);}
            int b=i;while(i<s.length()&&"-+0123456789.eE".indexOf(s.charAt(i))>=0)i++;String n=s.substring(b,i);if(!n.matches("-?(0|[1-9][0-9]*)(\\.[0-9]+)?([eE][+-]?[0-9]+)?"))throw new IllegalArgumentException("Bad number");if(n.indexOf('.')<0&&n.indexOf('e')<0&&n.indexOf('E')<0)return Long.valueOf(n);double d=Double.parseDouble(n);if(!Double.isFinite(d))throw new IllegalArgumentException("Nonfinite");return d;}
        String string(){need('"');StringBuilder b=new StringBuilder();while(i<s.length()){char c=s.charAt(i++);if(c=='"')return b.toString();if(c<32)throw new IllegalArgumentException("Bad string");if(c=='\\'){if(i>=s.length())break;c=s.charAt(i++);switch(c){case '"':case '\\':case '/':break;case 'b':c='\b';break;case 'f':c='\f';break;case 'n':c='\n';break;case 'r':c='\r';break;case 't':c='\t';break;case 'u':if(i+4>s.length())throw new IllegalArgumentException("Bad unicode");c=(char)Integer.parseInt(s.substring(i,i+4),16);i+=4;break;default:throw new IllegalArgumentException("Bad escape");}}b.append(c);}throw new IllegalArgumentException("Unclosed string");}
        static String encode(Object o){if(o==null)return "null";if(o instanceof Number||o instanceof Boolean)return o.toString();if(o instanceof String){StringBuilder b=new StringBuilder("\"");for(char c:((String)o).toCharArray()){if(c=='"'||c=='\\')b.append('\\').append(c);else if(c<32)b.append(String.format("\\u%04x",(int)c));else b.append(c);}return b.append('"').toString();}if(o instanceof Map){StringJoiner j=new StringJoiner(",","{","}");for(Map.Entry<?,?>e:((Map<?,?>)o).entrySet())j.add(encode(e.getKey())+":"+encode(e.getValue()));return j.toString();}throw new IllegalArgumentException("Unsupported JSON");}
    }
}
