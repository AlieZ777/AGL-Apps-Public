// SPDX-License-Identifier: GPL-3.0-only
package bench.hmidemo;

import de.vw.mib.desktop.DesktopManager;
import de.vw.mib.desktop.internal.DesktopManagerImpl;
import de.vw.mib.widgets.Container;
import de.vw.mib.widgets.View;
import de.vw.mib.widgets.models.WidgetModel;
import java.util.ArrayList;
import java.util.List;

/** Native page adapter: owns mount, widget lifecycle, and native navigation.
 * All methods except Host.post's caller run on the native UI queue. */
public final class DemoPage {
    private final StageViewport viewport;
    private final Container parent;
    private final StudioHostPage panel;
    private final View page;
    private boolean initialized, activationAttempted, active;
    private volatile boolean closing;
    private DemoPage() {
        viewport=StageViewport.forScreen(screen());
        parent=viewport.mountParent();
        panel=new StudioHostPage(new StudioHostPage.Host(){
            public void post(Runnable action){MenuModule.ui().invoke(()->{if(!closing&&isMounted())action.run();});}
            public void back(){close();}
        },viewport.width,viewport.height,viewport);
        page=panel.widget();
    }
    static Container screen(){
        DesktopManager d=MenuModule.service(DesktopManager.class);
        if(!(d instanceof DesktopManagerImpl))throw new IllegalStateException("Native desktop unavailable");
        Object s=((DesktopManagerImpl)d).getScreen();
        if(!(s instanceof Container))throw new IllegalStateException("Native screen unavailable");
        return (Container)s;
    }
    static void checkScreen(){
        StageViewport v=StageViewport.forScreen(screen());
        if(v.width<1100||v.height<540||v.width>2000||v.height>1200)throw new IllegalStateException("Unsupported native stage size");
    }
    static DemoPage open(){
        DemoPage v=new DemoPage();
        try{
            v.parent.setChildren(v.viewport.childrenWithPage(v.page));
            v.initialized=true;v.page.init();
            v.activationAttempted=true;v.page.activate();v.active=true;
            v.panel.shown();v.parent.invalidate();return v;
        }catch(RuntimeException|LinkageError e){
            try{v.close();}catch(RuntimeException|LinkageError cleanup){e.addSuppressed(cleanup);}
            throw e;
        }
    }
    boolean isMounted(){return active&&!closing&&page.getParent()==parent&&viewport.isCurrent(screen());}
    void close(){
        closing=true;active=false;
        try{panel.close();}
        finally{
            try{if(activationAttempted){page.deActivate();activationAttempted=false;}}
            finally{
                try{if(initialized){page.deInit();initialized=false;}}
                finally{
                    WidgetModel[] current=parent.getChildren();
                    List<WidgetModel> keep=new ArrayList<>();
                    for(WidgetModel w:current)if(w!=page)keep.add(w);
                    if(keep.size()!=current.length){parent.setChildren(keep.toArray(new WidgetModel[0]));parent.invalidate();}
                }
            }
        }
    }
}
