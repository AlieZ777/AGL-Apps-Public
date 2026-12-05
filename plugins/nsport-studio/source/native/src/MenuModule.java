// SPDX-License-Identifier: GPL-3.0-only
// Adapted from AGL-Apps/plugins/ble-tpms; see ../SOURCES.md.
package bench.hmidemo;

import de.vw.mib.app.framework.AppDefinition;
import de.vw.mib.app.framework.assembly.*;
import de.vw.mib.cio.*;
import de.vw.mib.cio.app.framework.AppFrameworkCioFactory;
import de.vw.mib.cio.framework.ScriptWidgetCioService;
import de.vw.mib.configuration.ConfigurationManager;
import de.vw.mib.event.dispatcher.FrameworkEventDispatcher;
import de.vw.mib.timer.Invoker;
import org.dsi.ifc.global.ResourceLocator;
import org.osgi.framework.*;
import java.nio.file.*;
import java.util.concurrent.*;

/** Owned appended native grid CIO; never replaces BetterMEB or a factory entry. */
public final class MenuModule {
    public static final String APP="NSportStudioNative", INTENT="NSportStudioNativeOpen", LABEL="N-SPORT";
    private static final String CLASS="MenuAction", USAGE="GridMenuAction";
    private static final AppDefinition DEFINITION=new AppDefinition.EmptyAppDefinition(){public String getAppName(){return APP;}public String getAppInstanceName(){return APP;}};
    private volatile ContentInformationObject entry;
    private volatile boolean enabled, cancelled;
    private String filterName;
    private MenuModule(){}
    public static <T>T service(Class<T> type){BundleContext context=de.vw.mib.widgets.internal.ServiceManager.bundleContext;if(context==null)throw new IllegalStateException("Original OSGi context unavailable");ServiceReference reference=context.getServiceReference(type.getName());if(reference==null)throw new IllegalStateException("Missing HMI service "+type.getSimpleName());try{Object result=context.getService(reference);if(!type.isInstance(result))throw new IllegalStateException("Incompatible HMI service "+type.getSimpleName());return type.cast(result);}finally{context.ungetService(reference);}}
    public static Invoker ui(){Invoker invoker=de.vw.mib.widgets.internal.ServiceManager.eventDispatcher;if(invoker==null)throw new IllegalStateException("HMI UI queue unavailable");return invoker;}
    private static <T>T queued(Invoker invoker,Callable<T> work)throws Exception{FutureTask<T> task=new FutureTask<>(work);invoker.invoke(task);try{return task.get(4,TimeUnit.SECONDS);}catch(TimeoutException timeout){task.cancel(false);throw timeout;}catch(ExecutionException error){Throwable cause=error.getCause();if(cause instanceof Exception)throw(Exception)cause;if(cause instanceof Error)throw(Error)cause;throw error;}}
    public static MenuModule create(){return new MenuModule();}
    public void install(Path root,Runnable open)throws Exception{
        Path icon=root.resolve("hmi/demo-icon.png").toRealPath();if(!Files.isRegularFile(icon))throw new IllegalArgumentException("HMI demo icon missing");
        queued(ui(),()->{DemoPage.checkScreen();return null;});MenuModule module=this;
        try {queued(service(FrameworkEventDispatcher.class),()->{if(module.cancelled)throw new IllegalStateException("Menu registration cancelled");module.filterName=filter();CioDictionary dictionary=service(CioDictionary.class);for(CioIntent cio:dictionary.getCioIntents(CLASS))if(INTENT.equals(cio.getCioIntentName()))throw new IllegalStateException("HMI demo menu is already owned by another agent");
            try{module.entry=service(AppFrameworkCioFactory.class).createCio(DEFINITION).setCioName(CLASS).setCioIntentName(INTENT).register(CLASS,USAGE,new CioExecutor(){public boolean onCioIntentRegistration(ContentInformationObject cio){return ALLOW_REGISTRATION;}public void execute(ContentInformationObject cio,CioActionParameters params){if(module.enabled&&!module.cancelled&&cio==module.entry)ui().invoke(()->{if(module.enabled&&!module.cancelled)open.run();});}});
                module.entry.setCustomTextOfVisualization(LABEL);module.entry.setCustomDynamicImage(new ResourceLocator(icon.toUri().toASCIIString()));module.entry.setAvailable(true);module.entry.setVisible(true);
                module.verify(icon);synchronized(module){if(module.cancelled)throw new IllegalStateException("Late menu registration cancelled");module.enabled=true;}return null;
            }catch(Exception|LinkageError error){if(module.entry!=null&&module.entry.isRegistered())module.entry.unregister();module.entry=null;throw error;}
        });return;}catch(Exception|LinkageError error){
            synchronized(module){module.cancelled=true;module.enabled=false;}
            // Cancel may race a running framework callable after its final check. The cleanup is
            // serialized on the SAME framework queue, so it runs after any late registration.
            try{FutureTask<Void> cleanup=new FutureTask<>(()->{module.unregister();return null;});
                service(FrameworkEventDispatcher.class).invoke(cleanup);
                // Keep a timed-out cleanup queued: it must withdraw this exact old entry
                // even when the original HMI framework is temporarily unresponsive.
                cleanup.get(4,TimeUnit.SECONDS);
            }
            catch(Exception|LinkageError cleanup){error.addSuppressed(cleanup);}
            throw error;
        }
    }
    private static String filter(){ConfigurationManager config=service(ConfigurationManager.class);String name=config.isFeatureFlagSet(667)?"DefaultSkodaSimpleGridMenuOrder":"DefaultSimpleGridMenuOrder";AppDefinitionDataProvider data=config.getAppDefinitionDataProvider();if(data==null)throw new IllegalStateException("HMI app definitions unavailable");for(CioFilterData f:data.getCioFilters())if(name.equals(f.getCioFilterName())&&f.getMode()==CioFilterData.APPEND_MODE&&CLASS.equals(f.getCioIntentClassNameRef())&&USAGE.equals(f.getUsage()))return name;throw new IllegalStateException("Grid filter does not allow appended menu actions");}
    private void verify(Path icon){if(entry==null||!entry.isRegistered())throw new IllegalStateException("HMI demo CIO unregistered");boolean found=false;for(CioIntent intent:service(CioDictionary.class).getCioIntentsByFilter(filterName))if(intent.getCioIntentId()==entry.getCioIntentId())found=intent.isAvailable()&&intent.isVisible();ScriptWidgetCioService visual=service(ScriptWidgetCioService.class);ResourceLocator image=visual.getResourceLocator(entry.getCioIntentId());if(!found||!LABEL.equals(visual.getText(entry.getCioIntentId()))||image==null||!icon.toUri().toASCIIString().equals(image.getUrl()))throw new IllegalStateException("HMI demo grid visualization mismatch");}
    private void unregister(){if(entry!=null&&entry.isRegistered())entry.unregister();entry=null;}
    public void remove()throws Exception{synchronized(this){enabled=false;cancelled=true;}queued(service(FrameworkEventDispatcher.class),()->{unregister();for(CioIntent intent:service(CioDictionary.class).getCioIntents(CLASS))if(INTENT.equals(intent.getCioIntentName()))throw new IllegalStateException("HMI demo menu still present");return null;});}
    public boolean isRegistered(){return enabled&&!cancelled&&entry!=null&&entry.isRegistered();}
}
