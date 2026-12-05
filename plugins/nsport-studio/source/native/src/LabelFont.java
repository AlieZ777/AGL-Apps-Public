// SPDX-License-Identifier: GPL-3.0-only
// Adapted from AGL-Apps/plugins/ble-tpms; see ../SOURCES.md.
package bench.hmidemo;

import de.vw.mib.graphics.font.FontAttribs;
import de.vw.mib.widgets.Container;
import de.vw.mib.widgets.models.TextAreaModel;
import de.vw.mib.widgets.models.WidgetModel;
import de.vw.mib.widgets.params.WidgetParams;

final class LabelFont {
    static FontAttribs fromScreen(Container screen) {
        FontAttribs existing = findFont(screen, 0);
        return new FontAttribs(existing == null ? WidgetParams.DEFAULT_FONT_ATTRIBS : existing);
    }

    static boolean containsChinese(String text) {
        if (text == null) return false;
        for (int i = 0; i < text.length(); i++)
            if (Character.UnicodeScript.of(text.charAt(i)) == Character.UnicodeScript.HAN) return true;
        return false;
    }

    static FontAttribs forText(FontAttribs original, String text, int size) {
        // The OEM layout engine uses different glyph origins for a Latin face and its Chinese fallback.
        // Always use the verified CJK face, including numeric-only labels: an inherited
        // Latin face can clip the full line at larger sizes even when digits are supported.
        return new FontAttribs("ZYHei_GB18030_c.ttf", size, original.getStyle());
    }

    private static FontAttribs findFont(WidgetModel widget, int depth) {
        if (depth > 12) return null;
        if (widget instanceof TextAreaModel) {
            FontAttribs font = ((TextAreaModel) widget).get_font();
            if (font != null && !font.isEmpty()) return font;
        }
        if (widget instanceof Container) {
            for (WidgetModel child : ((Container) widget).getChildren()) {
                FontAttribs font = findFont(child, depth + 1);
                if (font != null) return font;
            }
        }
        return null;
    }
}
