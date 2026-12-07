import carlife.plugin.fullscreen.v012.CarLifeAgent12;
import java.io.File;
import java.lang.reflect.Field;
import java.lang.reflect.Method;
import java.net.URL;
import java.net.URLClassLoader;
import java.nio.file.Files;
import java.util.ArrayList;
import java.util.List;

public final class AgentHarness {
    public static class Node {
        String name; int x, y, width, height; boolean visible = true, fail;
        Node parent; List<Node> children = new ArrayList<Node>();
        Node(String name, int x, int y, int width, int height) { this.name=name; this.x=x; this.y=y; this.width=width; this.height=height; }
        Node add(Node child) { children.add(child); child.parent=this; return child; }
        public String get_name(){return name;}
        public int get_x(){return x;} public int get_y(){return y;}
        public int get_width(){return width;} public int get_height(){return height;}
        public void set_x(int value){x=value;} public void set_y(int value){y=value;}
        public void set_width(int value){if(fail){fail=false;throw new IllegalStateException("layout failed");}width=value;}
        public void set_height(int value){height=value;}
        public boolean is_visible(){return visible;} public void set_visible(boolean value){visible=value;}
        public Node getParent(){return parent;}
        public Node[] getChildren(){return children.toArray(new Node[0]);}
        public void set_width(String wrong){throw new AssertionError("wrong overload");}
    }
    public static final class ListNode extends Node {
        ListNode(){super("list",0,0,1,1);}
        public Iterable<Node> items(){return children;}
    }
    public static final class Ui { public void invoke(Runnable task){task.run();} }
    public static final class Desktop { Node root; Desktop(Node root){this.root=root;} public Object getScreen(){return root;} }
    public static final class Context {
        final Desktop desktop; Context(Node root){desktop=new Desktop(root);}
        public Object getServiceReference(String name){return this;}
        public Object getService(Object reference){return desktop;}
        public Object getService(String wrong){throw new AssertionError("wrong overload");}
        public boolean ungetService(Object reference){return true;}
    }
    static Object invoke(String name, Class<?>[] types, Object... args)throws Exception {
        Method method=CarLifeAgent12.class.getDeclaredMethod(name,types);method.setAccessible(true);
        try{return method.invoke(null,args);}catch(java.lang.reflect.InvocationTargetException e){throw (Exception)e.getCause();}
    }
    static void field(String name,Object value)throws Exception{Field f=CarLifeAgent12.class.getDeclaredField(name);f.setAccessible(true);f.set(null,value);}
    static void check(boolean condition,String message){if(!condition)throw new AssertionError(message);}
    static void restore()throws Exception{invoke("restore",new Class<?>[0]);}
    static void apply(Node root,Node view)throws Exception{invoke("apply",new Class<?>[]{Object.class,Object.class},root,view);}
    public static void main(String[] args)throws Exception {
        if(args.length==1&&args[0].equals("--bootstrap")){
            Class<?> manager=Class.forName("de.vw.mib.widgets.internal.ServiceManager",false,null);
            check(manager.getProtectionDomain().getCodeSource()==null,"actual bootstrap class has no CodeSource");
            invoke("verifyFirmware",new Class<?>[]{Class.class},manager);
            System.out.println("Pinned bootstrap HMI JAR verification OK");
            return;
        }
        for(int[] resolution:new int[][]{{1560,700},{1920,860},{1280,720}}){
            Node screen=new Node("Screen",0,0,resolution[0],resolution[1]);
            Node sidebar=screen.add(new Node("ScreenAreaMainBar",0,0,240,resolution[1]));
            sidebar.visible=false;
            Node stage=screen.add(new Node("ScreenAreaStage",240,0,resolution[0]-240,resolution[1]));
            Node view=stage.add(new Node("CARLIFE_MAIN",12,8,1000,650));
            Node canvas=view.add(new Node("Canvas",5,6,990,640));
            view.children.add(null);view.children.add(view); // Sparse arrays and cycles cannot wedge traversal.
            apply(screen,view);
            check(stage.x==0&&stage.width==resolution[0]&&canvas.height==resolution[1],"dynamic fullscreen geometry");
            restore();
            check(stage.x==240&&stage.width==resolution[0]-240&&view.x==12&&canvas.x==5&&!sidebar.visible,"exact restore");
            canvas.fail=true;
            try{apply(screen,view);throw new AssertionError("expected mutation failure");}catch(IllegalStateException expected){}
            check(stage.x==240&&canvas.width==990&&!sidebar.visible,"partial apply must roll back");
            field("dispatcher",new Ui());field("context",new Context(screen));
            File status=File.createTempFile("carlife-status",".txt");
            CarLifeAgent12.agentmain("action=monitor;status="+status,null);
            CarLifeAgent12.agentmain("action=monitor;status="+status,null); // Idempotent monitor start.
            Thread.sleep(1000);
            check(stage.width==resolution[0],"monitor applies fullscreen");
            CarLifeAgent12.agentmain("action=restore;status="+status,null);
            Thread.sleep(700);
            check(stage.x==240&&stage.width==resolution[0]-240,"stopped monitor cannot reapply");
            check(new String(Files.readAllBytes(status.toPath()),"UTF-8").contains("restored=true"),"restore acknowledged");
            status.delete();
            Node foreign=screen.add(new Node("CARLIFE_MAIN",1,2,3,4));
            try{apply(screen,foreign);throw new AssertionError("missing stage accepted");}catch(IllegalStateException expected){}
            check(foreign.x==1&&foreign.width==3,"unsupported layout unchanged");
        }
        // Verify the exact real HMI CodeSource for every declared firmware, and reject fixtures.
        for(int i=0;i<args.length;i+=2){
            URLClassLoader loader=new URLClassLoader(new URL[]{new File(args[i]).toURI().toURL(),new File(args[i+1]).toURI().toURL()},null);
            Class<?> manager=Class.forName("de.vw.mib.widgets.internal.ServiceManager",false,loader);
            invoke("verifyFirmware",new Class<?>[]{Class.class},manager);loader.close();
        }
        try{invoke("verifyFirmware",new Class<?>[]{Class.class},AgentHarness.class);throw new AssertionError("unknown firmware accepted");}
        catch(IllegalStateException expected){}
        System.out.println("Agent geometry, rollback, lifecycle and pinned firmware checks OK");
    }
}
