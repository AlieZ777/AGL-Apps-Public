package bench.hmidemo;
import com.sun.net.httpserver.HttpServer;
import java.net.*;
import java.io.*;
import java.nio.charset.StandardCharsets;
public class PreviewGuardTest {
 static String speed="0",age="10",valid="true",playing="false",road="false",request="false",preview="false",rpm="850";
 static int passed;
 static void send(com.sun.net.httpserver.HttpExchange x,String s)throws IOException{if(!"GET".equals(x.getRequestMethod()))throw new AssertionError("non GET");byte[]b=s.getBytes(StandardCharsets.UTF_8);x.sendResponseHeaders(200,b.length);try(OutputStream o=x.getResponseBody()){o.write(b);}}
 static void check(StudioClient c,boolean want,String label)throws Exception{if(c.stationaryIdle()!=want)throw new AssertionError(label);passed++;System.out.println("PASS "+label);}
 public static void main(String[]a)throws Exception{HttpServer h=HttpServer.create(new InetSocketAddress("127.0.0.1",0),0),s=HttpServer.create(new InetSocketAddress("127.0.0.1",0),0);h.createContext(StudioClient.SETTINGS,x->send(x,"{\"values\":{\"roadtest\":"+request+",\"preview\":"+preview+"},\"revision\":1}"));s.createContext("/status",x->send(x,"{\"data\":{\"speed_kph\":"+speed+",\"sample_age_ms\":"+age+",\"valid\":"+valid+",\"target_rpm\":"+rpm+"},\"playing\":"+playing+",\"roadtest\":"+road+"}"));h.start();s.start();try{StudioClient c=new StudioClient(h.getAddress().getPort(),s.getAddress().getPort());check(c,true,"fresh zero speed and stopped");speed="0.01";check(c,false,"movement");speed="0";age="500";check(c,false,"stale");age="10";valid="false";check(c,false,"invalid");valid="true";playing="true";check(c,false,"audio playing");playing="false";road="true";check(c,false,"road active");road="false";request="true";check(c,false,"road requested");request="false";preview="true";check(c,false,"preview requested");preview="false";rpm="null";check(c,false,"missing rpm");rpm="850";s.stop(0);try{c.stationaryIdle();throw new AssertionError("offline");}catch(IOException good){passed++;System.out.println("PASS backend offline");}System.out.println("TOTAL "+passed);}finally{h.stop(0);s.stop(0);}}
}
