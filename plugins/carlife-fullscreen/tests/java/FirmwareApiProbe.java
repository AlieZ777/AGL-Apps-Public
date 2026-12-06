import de.vw.mib.widgets.models.WidgetModel;
import de.vw.mib.widgets.models.ContainerModel;
import de.vw.mib.desktop.internal.DesktopManagerImpl;
import de.vw.mib.timer.Invoker;
import org.osgi.framework.BundleContext;
import org.osgi.framework.ServiceReference;

/** Compile against each real firmware; never include this probe in the package. */
public final class FirmwareApiProbe {
    public static void probe(WidgetModel widget, ContainerModel container, DesktopManagerImpl desktop) {
        widget.set_x(widget.get_x());
        widget.set_y(widget.get_y());
        widget.set_width(widget.get_width());
        widget.set_height(widget.get_height());
        widget.set_visible(widget.is_visible());
        widget.get_name();
        widget.getParent();
        container.getChildren();
        desktop.getScreen();
        Invoker ui = de.vw.mib.widgets.internal.ServiceManager.eventDispatcher;
        ui.invoke(new Runnable() { public void run() {} });
        BundleContext context = de.vw.mib.widgets.internal.ServiceManager.bundleContext;
        ServiceReference reference = context.getServiceReference("de.vw.mib.desktop.DesktopManager");
        context.getService(reference);
        context.ungetService(reference);
    }
}
