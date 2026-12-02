package iped.engine.task;

import static org.junit.Assert.assertEquals;
import static org.junit.Assert.assertFalse;
import static org.junit.Assert.assertTrue;

import org.apache.tika.metadata.Metadata;
import org.junit.Test;

public class SignatureReportTaskTest {

    @Test
    public void unsignedPdfWithZeroCountIsNotReported() {
        Metadata m = new Metadata();
        m.set("signature:count", "0");
        assertFalse(SignatureReportTask.hasSignature(m));
        assertFalse(SignatureReportTask.hasSignature(new Metadata()));
    }

    @Test
    public void signedItemIsReported() {
        Metadata m = new Metadata();
        m.set("signature:count", "2");
        assertTrue(SignatureReportTask.hasSignature(m));

        Metadata sub = new Metadata();
        sub.set("signature:status", "invalid");
        assertTrue(SignatureReportTask.hasSignature(sub));
    }

    @Test
    public void quoteEscapesAndRemovesControlCharacters() {
        assertEquals("\"\"", SignatureReportTask.quote(null));
        assertEquals("\"a\"\"b\"", SignatureReportTask.quote("a\"b"));
        assertEquals("\"ab\"", SignatureReportTask.quote("a\r\nb"));
        assertEquals("\"João | Maria\"", SignatureReportTask.quote("  João | Maria "));
    }
}
