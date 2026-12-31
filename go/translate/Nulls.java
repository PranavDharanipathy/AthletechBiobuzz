import com.sun.source.tree.*;
import com.sun.source.util.*;
import java.util.*;
import javax.lang.model.element.*;
import javax.lang.model.type.*;

//what can never be null, so no "null" text and no typed nil has to be handled
final class Nulls {

    private final Model m;
    final Map<Element, List<Tree>> assigned = new HashMap<>();
    final Map<Element, List<Tree>> returns = new HashMap<>();
    private final Map<Element, Boolean> known = new HashMap<>();

    Nulls(Model m) { this.m = m; }

    private List<Tree> of(Element e) { return assigned.computeIfAbsent(e, k -> new ArrayList<>()); }

    void scan(CompilationUnitTree u) {

        new TreeScanner<Void, Void>() {
            private Element method;

            @Override
            public Void visitMethod(MethodTree t, Void v) {
                Element keep = method;
                method = m.element(t);
                super.visitMethod(t, v);
                method = keep;
                return null;
            }

            @Override
            public Void visitLambdaExpression(LambdaExpressionTree t, Void v) {
                Element keep = method;
                method = null;
                super.visitLambdaExpression(t, v);
                method = keep;
                return null;
            }

            @Override
            public Void visitReturn(ReturnTree t, Void v) {
                if (method != null && t.getExpression() != null) returns.computeIfAbsent(method, k -> new ArrayList<>()).add(t.getExpression());
                return super.visitReturn(t, v);
            }

            @Override
            public Void visitVariable(VariableTree t, Void v) {
                Element e = m.element(t);
                if (e != null && t.getInitializer() != null) of(e).add(t.getInitializer());
                return super.visitVariable(t, v);
            }

            @Override
            public Void visitAssignment(AssignmentTree t, Void v) {
                Element e = m.element(Model.strip(t.getVariable()));
                if (e != null) of(e).add(t.getExpression());
                return super.visitAssignment(t, v);
            }
        }.scan(u, null);
    }

    boolean never(Element e) {

        Boolean k = known.get(e);
        if (k != null) return k;
        known.put(e, false);
        boolean r = never0(e);
        known.put(e, r);
        return r;
    }

    private boolean never0(Element e) {

        if (e instanceof ExecutableElement x) {
            if (x.getKind() != ElementKind.METHOD || !m.decl.containsKey(e)) return false;
            TypeElement c = Model.typeOf(e);
            boolean fixed = Model.isStatic(e) || c.getKind() == ElementKind.CLASS && !m.family.virtual(e);
            List<Tree> r = returns.get(e);
            return fixed && r != null && r.stream().allMatch(this::never);
        }
        List<Tree> a = assigned.get(e);
        if (e.getKind() == ElementKind.EXCEPTION_PARAMETER) return true;
        if (a == null || a.isEmpty()) return false;
        if (e.getKind() == ElementKind.LOCAL_VARIABLE || e.getKind() == ElementKind.RESOURCE_VARIABLE) return a.stream().allMatch(this::never);
        if (e.getKind() != ElementKind.FIELD) return false;
        boolean inits = m.decl.get(e) instanceof VariableTree v && v.getInitializer() != null;
        if (Model.isFinal(e)) return a.stream().allMatch(this::never);
        return inits && e.getModifiers().contains(Modifier.PRIVATE) && a.stream().allMatch(this::never);
    }

    boolean never(Tree t) {

        if (t instanceof ParenthesizedTree p) return never(p.getExpression());
        TypeMirror type = m.type(t);
        if (Model.isPrim(type)) return true;
        switch (t.getKind()) {
            case NULL_LITERAL: return false;
            case STRING_LITERAL, NEW_CLASS, NEW_ARRAY, LAMBDA_EXPRESSION, MEMBER_REFERENCE, PLUS, PLUS_ASSIGNMENT: return true;
            case ASSIGNMENT: return never(((AssignmentTree) t).getExpression());
            case CONDITIONAL_EXPRESSION: return never(((ConditionalExpressionTree) t).getTrueExpression()) && never(((ConditionalExpressionTree) t).getFalseExpression());
            case IDENTIFIER, MEMBER_SELECT: {
                Element e = m.element(t);
                if (t instanceof IdentifierTree i && i.getName().contentEquals("this")) return true;
                if (e == null || e.getKind() == ElementKind.ENUM_CONSTANT) return true;
                if (e instanceof VariableElement v && v.getConstantValue() != null) return true;
                return never(e);
            }
            case METHOD_INVOCATION: {
                MethodInvocationTree c = (MethodInvocationTree) t;
                Element e = m.element(Model.strip(c.getMethodSelect()));
                if (e == null) return false;
                if (m.isOurs(e)) return never(e);
                String q = Model.typeOf(e).getQualifiedName().toString(), n = e.getSimpleName().toString();
                if (q.equals("java.lang.String") || q.equals("java.lang.StringBuilder") || q.equals("java.lang.AbstractStringBuilder") || q.equals("java.lang.Enum") || q.equals("java.nio.file.Paths")) return true;
                if (n.equals("toString") || n.equals("clone")) return true;
                return Set.of("java.util.Arrays", "java.util.Collections", "java.lang.Double", "java.lang.Integer", "java.lang.Long", "java.lang.Boolean").contains(q);
            }
            default: return false;
        }
    }
}
