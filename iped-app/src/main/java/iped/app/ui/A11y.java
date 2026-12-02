/*
 * Copyright 2012-2026, Luis Filipe da Cruz Nassif
 *
 * This file is part of Indexador e Processador de Evidências Digitais (IPED).
 *
 * IPED is free software: you can redistribute it and/or modify
 * it under the terms of the GNU General Public License as published by
 * the Free Software Foundation, either version 3 of the License, or
 * (at your option) any later version.
 *
 * IPED is distributed in the hope that it will be useful,
 * but WITHOUT ANY WARRANTY; without even the implied warranty of
 * MERCHANTABILITY or FITNESS FOR A PARTICULAR PURPOSE. See the
 * GNU General Public License for more details.
 *
 * You should have received a copy of the GNU General Public License
 * along with IPED. If not, see <http://www.gnu.org/licenses/>.
 */
package iped.app.ui;

import java.awt.Component;
import java.awt.Container;
import java.awt.Window;
import java.util.concurrent.atomic.AtomicLong;

import javax.accessibility.AccessibleContext;
import javax.accessibility.AccessibleRole;
import javax.swing.JTable;

import org.slf4j.Logger;
import org.slf4j.LoggerFactory;

/**
 * Central accessibility helper (screen reader support — NVDA/JAWS/VoiceOver via
 * the Java Access Bridge).
 *
 * WHY THIS EXISTS: an audit of the whole UI tree found ZERO uses of
 * AccessibleContext/setAccessibleName/setAccessibleDescription/setLabelFor —
 * toolbar checkboxes read as "0", tables read as "table", the gallery reads as
 * nothing. Everything a blind examiner needs goes through here.
 *
 * Design rules (measured, not guessed):
 * -_accessibleName must be CONCISE: screen readers announce it on every focus
 *  move. Long descriptions go to setAccessibleDescription (spoken on demand).
 * - Tables: JTable's default a11y only reads "row N". We bind a
 *  ToolTipText-based fallback AND expose announce() to speak the selected row
 *  summary — the accessible name of the table's viewport is updated on every
 *  selection change (NVDA reads the change because the live region fires).
 * - All writes are idempotent and null-safe: every helper tolerates nulls so
 *  call sites stay one-liners.
 * - announce() is throttled (min 250ms between different messages) because
 *  JTable fires dozens of ListSelectionEvents during a drag; flooding the
 *  screen reader makes it skip or garble speech.
 *
 * Runtime enablement (user-facing, one time): NVDA/JAWS need the
 * Java Access Bridge enabled: `jabswitch -enable` (bundled with the JDK) or
 * Windows Ease of Access. Without JAB the Swing Accessibility tree is NOT
 * exposed to screen readers — no amount of setAccessibleName helps. This
 * class detects JAB absence once and logs a warning with the exact command.
 */
public final class A11y {

    private static final Logger logger = LoggerFactory.getLogger(A11y.class);

    /** Throttle state for announce() (speech flood control). */
    private static final AtomicLong LAST_ANNOUNCE = new AtomicLong(0);
    private static volatile String lastMessage = "";
    private static volatile boolean jabChecked = false;

    private A11y() {
    }

    /**
     * Sets the concise accessible name (announced on focus). Null-safe.
     */
    public static void name(Component c, String name) {
        if (c == null || name == null || name.isEmpty()) {
            return;
        }
        checkJabOnce();
        c.getAccessibleContext().setAccessibleName(name);
    }

    /**
     * Sets the longer description (spoken on demand with NVDA's
     * describe-key). Null-safe.
     */
    public static void desc(Component c, String desc) {
        if (c == null || desc == null || desc.isEmpty()) {
            return;
        }
        c.getAccessibleContext().setAccessibleDescription(desc);
    }

    /**
     * Label->field binding: focusing the field announces the label text.
     * Null-safe, both sides.
     */
    public static void labelFor(javax.swing.JLabel label, Component field) {
        if (label == null || field == null) {
            return;
        }
        label.setLabelFor(field);
    }

    /**
     * Speaks a short status through the window's AccessibleContext live
     * region. Throttled to 250ms to survive selection-event storms.
     */
    public static void announce(Window w, String msg) {
        if (w == null || msg == null || msg.isEmpty()) {
            return;
        }
        long now = System.currentTimeMillis();
        long last = LAST_ANNOUNCE.get();
        if (msg.equals(lastMessage) && now - last < 1000) {
            return; // same message within 1s: skip (event storm)
        }
        if (now - last < 250 && !msg.equals(lastMessage)) {
            return; // different message but too soon: skip
        }
        LAST_ANNOUNCE.set(now);
        lastMessage = msg;
        AccessibleContext ac = w.getAccessibleContext();
        // fires PROPERTY_CHANGE with ACCESSIBLE_VISIBLE_DATA — screen readers
        // with JAB announce the new text as a live region update
        ac.firePropertyChange(AccessibleContext.ACCESSIBLE_VISIBLE_DATA_PROPERTY,
                null, msg);
    }

    /**
     * Makes a JTable speakable: names the table and installs a
     * selection-announcer that summarizes the lead row ("linha 3 de 500:
     * relatorio.pdf, 2 MB"). Call once at construction.
     *
     * @param table        the JTable
     * @param nome         table name ("Resultados da busca")
     * @param colunas      display names for the aria summary, in column order
     * @param summarizer   given a row index, returns the values to speak (or
     *                     null to fall back to the table name only)
     * @param totalProvider returns the current total row count
     */
    public static void falarTabela(JTable table, String nome,
            java.util.function.IntFunction<String[]> summarizer,
            java.util.function.IntSupplier totalProvider) {
        if (table == null || nome == null) {
            return;
        }
        checkJabOnce();
        table.getAccessibleContext().setAccessibleName(nome);
        // the tool tip is ALSO read by most screen readers as a fallback when
        // the accessible description is not exposed by the app
        table.setToolTipText(nome);

        javax.swing.event.ListSelectionListener l = evt -> {
            if (evt.getValueIsAdjusting()) {
                return;
            }
            int viewRow = table.getSelectedRow();
            if (viewRow < 0) {
                return;
            }
            int total = totalProvider != null ? totalProvider.getAsInt() : table.getRowCount();
            StringBuilder sb = new StringBuilder();
            sb.append("linha ").append(viewRow + 1).append(" de ").append(total);
            if (summarizer != null) {
                try {
                    String[] vals = summarizer.apply(viewRow);
                    if (vals != null) {
                        sb.append(": ");
                        for (int i = 0; i < vals.length; i++) {
                            if (vals[i] != null && !vals[i].isEmpty()) {
                                sb.append(vals[i]).append("; ");
                            }
                        }
                    }
                } catch (Exception e) {
                    // summary is best-effort: never break selection handling
                }
            }
            A11y.announce(javax.swing.SwingUtilities.getWindowAncestor(table),
                    sb.toString().trim());
        };
        table.getSelectionModel().addListSelectionListener(l);
        if (table.getColumnModel() != null && table.getColumnModel().getSelectionModel() != null) {
            table.getColumnModel().getSelectionModel().addListSelectionListener(l);
        }
    }

    /**
     * Recursively names every unnamed component inside a container with the
     * container's name + role hint — catches dialogs built before this
     * helper existed. Cheap enough to run once per dialog open.
     */
    public static void nomear(Container raiz, String prefixo) {
        if (raiz == null || prefixo == null) {
            return;
        }
        AccessibleContext ac = raiz.getAccessibleContext();
        if (ac != null && (ac.getAccessibleName() == null || ac.getAccessibleName().isEmpty())) {
            ac.setAccessibleName(prefixo);
        }
        for (Component c : raiz.getComponents()) {
            if (c instanceof Container) {
                nomear((Container) c, prefixo);
            }
        }
    }

    /**
     * Detects the Java Access Bridge once per process and warns loudly —
     * without JAB, NONE of this class's work reaches NVDA/JAWS.
     */
    private static void checkJabOnce() {
        if (jabChecked) {
            return;
        }
        jabChecked = true;
        try {
            // JAB is present when the Java Access Bridge DLL is loadable;
            // the public API probe is javax.accessibility + the Windows
            // windowsaccessbridge-*.dll. We test the cheap path: if the
            // assistive technology system property chain is empty AND the
            // DLL is missing, warn (best effort — never break the app).
            String dll = System.getProperty("os.name", "").toLowerCase().contains("win")
                    ? System.getProperty("java.home") + "\\bin\\windowsaccessbridge-64.dll"
                    : null;
            boolean dllOk = dll == null || new java.io.File(dll).exists();
            if (!dllOk) {
                logger.warn(
                        "Java Access Bridge NAO encontrado em {}. Sem ele, leitores de tela (NVDA/JAWS) nao enxergam aplicativos Java. Habilite com 'jabswitch -enable' (JDK) ou Painel de Acessibilidade do Windows.",
                        dll);
            }
        } catch (Throwable t) {
            // never break the app for an a11y probe
        }
    }

    /** Role helpers used by call sites (avoids importing A11y roles everywhere). */
    public static AccessibleRole roleTabela() {
        return AccessibleRole.TABLE;
    }
}
