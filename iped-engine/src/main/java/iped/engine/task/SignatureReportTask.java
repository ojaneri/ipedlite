package iped.engine.task;

import java.io.File;
import java.io.IOException;
import java.io.OutputStreamWriter;
import java.io.Writer;
import java.nio.charset.StandardCharsets;
import java.nio.file.Files;
import java.util.Arrays;
import java.util.List;

import org.apache.tika.metadata.Metadata;

import iped.configuration.Configurable;
import iped.data.IItem;
import iped.engine.config.ConfigurationManager;
import iped.engine.config.EnableTaskProperty;
import iped.engine.util.Util;
import iped.properties.BasicProps;

/**
 * Writes Signatures.csv, next to FileList.csv, with one row for each item that
 * carries digital signature metadata (the "signature:" fields filled by the PDF
 * signature extractor): the PDF itself, with the summary of all its signatures,
 * and each per-signature subitem, with the details of one signature.
 *
 * It exists so tools that do not open the Lucene index, like the IPED Lite Hub,
 * can list signed documents, signers and invalid signatures. It does not support
 * --continue or --restart: the file is rewritten on every run.
 */
public class SignatureReportTask extends AbstractTask {

    private static final String ENABLE_PARAM = "enableSignatureReport";

    public static final String CSV_NAME = "Signatures.csv";

    private static final String PREFIX = "signature:";

    /** Column name and the metadata key it comes from. Multi-valued fields are joined with " | ". */
    private static final String[][] COLUMNS = { { "Type", PREFIX + "type" }, { "Status", PREFIX + "status" },
            { "StatusDetail", PREFIX + "statusDetail" }, { "Count", PREFIX + "count" },
            { "Date", PREFIX + "date" }, { "DateSource", PREFIX + "dateSource" },
            { "CoversWholeDocument", PREFIX + "coversWholeDocument" }, { "SignerName", PREFIX + "signerName" },
            { "SignerCpf", PREFIX + "signerCpf" }, { "SignerCnpj", PREFIX + "signerCnpj" },
            { "SignerOrganization", PREFIX + "signerOrganization" }, { "SignerEmail", PREFIX + "signerEmail" },
            { "SignerSubjectDN", PREFIX + "signerSubjectDN" }, { "IssuerDN", PREFIX + "issuerDN" },
            { "CertificatePolicies", PREFIX + "certificatePolicies" },
            { "SignerCertSha256", PREFIX + "signerCertificateSha256" },
            { "CertNotBefore", PREFIX + "signerCertificateNotBefore" },
            { "CertNotAfter", PREFIX + "signerCertificateNotAfter" },
            { "TimestampDate", PREFIX + "timestampDate" }, { "TimestampAuthority", PREFIX + "timestampAuthority" },
            { "FieldName", PREFIX + "fieldName" }, { "Index", PREFIX + "index" } };

    private static final String JOIN = " | ";

    private static boolean enabled = false;
    private static Writer writer;
    private static File csvFile;

    @Override
    public List<Configurable<?>> getConfigurables() {
        return Arrays.asList(new EnableTaskProperty(ENABLE_PARAM));
    }

    @Override
    public boolean isEnabled() {
        return enabled;
    }

    @Override
    public void init(ConfigurationManager configurationManager) throws Exception {
        enabled = configurationManager.getEnableTaskProperty(ENABLE_PARAM);
        if (!enabled) {
            return;
        }
        synchronized (SignatureReportTask.class) {
            if (writer == null) {
                csvFile = new File(output.getParentFile(), CSV_NAME);
                Files.deleteIfExists(csvFile.toPath());
                writer = new OutputStreamWriter(Files.newOutputStream(csvFile.toPath()), StandardCharsets.UTF_8);
                writer.write('﻿');
                StringBuilder header = new StringBuilder("TrackId,ParentTrackId,Name,Path,MD5");
                for (String[] col : COLUMNS) {
                    header.append(',').append(col[0]);
                }
                writer.write(header.append("\r\n").toString());
            }
        }
    }

    @Override
    protected void process(IItem evidence) throws Exception {
        if (!enabled || evidence.getMetadata() == null) {
            return;
        }
        Metadata metadata = evidence.getMetadata();
        if (!hasSignature(metadata)) {
            return;
        }

        StringBuilder row = new StringBuilder();
        row.append(quote(Util.getTrackID(evidence)));
        row.append(',').append(quote(parentTrackId(evidence)));
        row.append(',').append(quote(evidence.getName()));
        row.append(',').append(quote(evidence.getPath()));
        row.append(',').append(quote((String) evidence.getExtraAttribute(HashTask.HASH.MD5.toString())));
        for (String[] col : COLUMNS) {
            row.append(',').append(quote(join(metadata.getValues(col[1]))));
        }
        row.append("\r\n");

        synchronized (SignatureReportTask.class) {
            if (writer != null) {
                writer.write(row.toString());
            }
        }
    }

    /**
     * True for an item that has at least one signature or document timestamp. The PDF
     * parser writes "signature:count = 0" on every unsigned PDF, which must not
     * become a row.
     */
    static boolean hasSignature(Metadata metadata) {
        if (metadata.get(PREFIX + "status") != null) {
            return true;
        }
        String count = metadata.get(PREFIX + "count");
        return count != null && !count.trim().isEmpty() && !"0".equals(count.trim());
    }

    private String parentTrackId(IItem item) {
        String parent = item.getExtraAttribute(BasicProps.PARENT_TRACK_ID) != null
                ? item.getExtraAttribute(BasicProps.PARENT_TRACK_ID).toString()
                : null;
        return parent == null ? "" : parent;
    }

    private static String join(String[] values) {
        return values == null ? "" : String.join(JOIN, values);
    }

    /** Quotes a CSV field, removing control characters. */
    static String quote(String value) {
        if (value == null) {
            return "\"\"";
        }
        StringBuilder sb = new StringBuilder(value.length() + 2);
        sb.append('"');
        for (char c : value.trim().toCharArray()) {
            if (c >= ' ' && !(c >= '\u007F' && c <= '\u009F')) {
                sb.append(c);
                if (c == '"') {
                    sb.append('"');
                }
            }
        }
        return sb.append('"').toString();
    }

    @Override
    public void finish() throws IOException {
        synchronized (SignatureReportTask.class) {
            if (writer != null) {
                writer.close();
                writer = null;
            }
        }
    }
}
